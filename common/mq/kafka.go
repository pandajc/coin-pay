package mq

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/logx"
)

// Config Kafka 连接配置（各服务 config 内嵌）
type Config struct {
	Brokers []string
}

// Broker Kafka 消息队列（td_v3 §4.3）
// 语义：at-least-once —— handler 返回 nil 才手动 commit；返回 error 不 commit，
// rebalance/重启后由 Kafka 重投（消费端靠信封 event_id 幂等去重，见 §9.1/§5.13）。
type Broker struct {
	brokers []string
	mu      sync.Mutex
	writers map[string]*kafka.Writer // topic → writer（懒创建）
}

func NewBroker(cfg Config) *Broker {
	return &Broker{
		brokers: cfg.Brokers,
		writers: make(map[string]*kafka.Writer),
	}
}

func (b *Broker) writer(topic string) *kafka.Writer {
	b.mu.Lock()
	defer b.mu.Unlock()
	if w, ok := b.writers[topic]; ok {
		return w
	}
	w := &kafka.Writer{
		Addr:                   kafka.TCP(b.brokers...),
		Topic:                  topic,
		Balancer:               &kafka.Hash{}, // 按 Key（业务单号）分区，保证单实体有序
		AllowAutoTopicCreation: true,          // 本地开发免建 topic；生产建议显式建（分区数 8）
	}
	b.writers[topic] = w
	return w
}

// Publish 投递信封到 topic（Key 作分区 key；主题强制 cpay. 前缀）。
// 瞬时错误（如新主题元数据传播期的 Unknown Topic）自动重试 3 次 × 1s
func (b *Broker) Publish(ctx context.Context, topic string, evt Event) error {
	topic = TopicName(topic)
	value, err := evt.Marshal()
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}
	msg := kafka.Message{Key: []byte(evt.Key), Value: value}
	var lastErr error
	for i := 0; i < 3; i++ {
		if lastErr = b.writer(topic).WriteMessages(ctx, msg); lastErr == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("kafka publish %s: %w (ctx canceled)", topic, lastErr)
		case <-time.After(time.Second):
		}
	}
	return fmt.Errorf("kafka publish %s: %w", topic, lastErr)
}

// Subscribe 订阅并循环消费（阻塞调用，main/cron 里用 go 关键字启动；ctx 取消即退出）。
// handler 返回 error 时不 commit —— 消息将由 Kafka 重投（at-least-once）。
// 反序列化失败的毒消息：记日志后 commit 跳过，避免堵塞分区。
func (b *Broker) Subscribe(ctx context.Context, topic, group string, handler func(context.Context, Event) error) error {
	topic = TopicName(topic)
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        b.brokers,
		GroupID:        group, // 同组多实例 = 负载均衡；不同组 = 广播（如 order/wallet 各自消费 payment.confirmed）
		Topic:          topic,
		MinBytes:       1,
		MaxBytes:       10 << 20,         // 10MB
		CommitInterval: 0,                // 0 = 手动 commit
		StartOffset:    kafka.FirstOffset, // 全新消费组从最早开始（配合全链 DB 幂等，重放安全收敛）；已有 offset 的组续读。
		// 反例（LastOffset）：主题被删重建后新组加入会静默丢掉存量消息——2026-12-22 集成实测踩坑
	})
	defer func() {
		if err := reader.Close(); err != nil {
			logx.Errorf("kafka reader close: %v", err)
		}
	}()

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil // 正常退出
			}
			logx.Errorf("kafka fetch %s: %v", topic, err)
			continue // broker 抖动：不退出，下轮重试
		}

		evt, decErr := DecodeEvent(msg.Value)
		if decErr != nil {
			logx.Errorf("poison message on %s: %v", topic, decErr)
			if err := reader.CommitMessages(ctx, msg); err != nil {
				return err
			}
			continue
		}

		if hErr := handler(ctx, evt); hErr != nil {
			logx.Errorf("handler %s failed (will redeliver): %v", topic, hErr)
			continue // 不 commit，等待重投
		}
		if cErr := reader.CommitMessages(ctx, msg); cErr != nil {
			return cErr
		}
	}
}

// EnsureTopics 显式预建主题（服务启动时对各自消费的 topic 调用一次）。
// 必要性：消费组晚于首条消息加入时，LastOffset 会跳过历史消息（消息丢失窗口）。
// 已存在的 topic 由 Kafka 返回 TOPIC_ALREADY_EXISTS，忽略即可。
func (b *Broker) EnsureTopics(topics ...string) error {
	c := &kafka.Client{Addr: kafka.TCP(b.brokers...)}
	req := &kafka.CreateTopicsRequest{}
	for _, t := range topics {
		req.Topics = append(req.Topics, kafka.TopicConfig{
			Topic:             TopicName(t),
			NumPartitions:     1,
			ReplicationFactor: 1,
		})
	}
	_, err := c.CreateTopics(context.Background(), req)
	// 主题已存在不算错误
	if err != nil && strings.Contains(err.Error(), "already exists") {
		return nil
	}
	return err
}

// Close 关闭全部 writer（进程退出前调用）
func (b *Broker) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var firstErr error
	for topic, w := range b.writers {
		if err := w.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("close writer %s: %w", topic, err)
		}
	}
	return firstErr
}
