package mq

// 集成测试：需要本机 Kafka(9092) 与 Redis(6379) 在跑；不可用则自动跳过。
// 运行：go test ./common/mq/ -v

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	itBroker  = "127.0.0.1:9093"
	itRedis   = "127.0.0.1:6379"
	itTimeout = 10 * time.Second
)

func kafkaUp() bool {
	c, err := net.DialTimeout("tcp", itBroker, time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func redisUp() bool {
	c := redis.NewClient(&redis.Options{Addr: itRedis})
	defer c.Close()
	return c.Ping(context.Background()).Err() == nil
}

// TestBrokerRoundTrip Kafka 发布→订阅往返（at-least-once + 手动 commit 语义）
func TestBrokerRoundTrip(t *testing.T) {
	if !kafkaUp() {
		t.Skip("Kafka(127.0.0.1:9093) 未启动，跳过")
	}
	ctx, cancel := context.WithTimeout(context.Background(), itTimeout)
	defer cancel()

	b := NewBroker(Config{Brokers: []string{itBroker}})
	defer b.Close()

	topic := TopicName(fmt.Sprintf("it.roundtrip.%d", time.Now().UnixNano()))
	evt, err := NewEvent("it.demo", "key-1", map[string]string{"hello": "world"})
	if err != nil {
		t.Fatalf("new event: %v", err)
	}

	got := make(chan Event, 16)
	go func() {
		_ = b.Subscribe(ctx, topic, "it-group-"+fmt.Sprint(time.Now().UnixNano()),
			func(_ context.Context, e Event) error {
				select {
				case got <- e:
				default:
				}
				return nil
			})
	}()

	// 订阅端就绪需要一点时间（加入消费组）
	time.Sleep(2 * time.Second)
	if err := b.Publish(ctx, topic, evt); err != nil {
		t.Fatalf("publish: %v", err)
	}

	select {
	case e := <-got:
		if e.EventID != evt.EventID {
			t.Fatalf("event_id 不一致: %s vs %s", e.EventID, evt.EventID)
		}
		var payload map[string]string
		if err := e.DecodePayload(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["hello"] != "world" {
			t.Fatalf("payload 不一致: %v", payload)
		}
	case <-time.After(itTimeout):
		t.Fatal("10s 内未收到消息")
	}
}

// TestTopicName 强制 cpay. 前缀归一化（纯逻辑，无外部依赖）
func TestTopicName(t *testing.T) {
	cases := map[string]string{
		"payment.confirmed":  "cpay.payment.confirmed",
		"cpay.sweep.request": "cpay.sweep.request",
	}
	for in, want := range cases {
		if got := TopicName(in); got != want {
			t.Fatalf("TopicName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestDelayQueue ZSet 延迟 → 到期回投原 topic（需要 Kafka + Redis）
func TestDelayQueue(t *testing.T) {
	if !kafkaUp() || !redisUp() {
		t.Skip("Kafka/Redis 未启动，跳过")
	}
	ctx, cancel := context.WithTimeout(context.Background(), itTimeout)
	defer cancel()

	b := NewBroker(Config{Brokers: []string{itBroker}})
	defer b.Close()
	rdb := redis.NewClient(&redis.Options{Addr: itRedis})
	defer rdb.Close()

	dq := NewDelayQueue(rdb, b)
	topic := TopicName(fmt.Sprintf("it.delay.%d", time.Now().UnixNano()))
	group := fmt.Sprintf("it-delay-group-%d", time.Now().UnixNano())
	if err := b.EnsureTopics(topic); err != nil {
		t.Fatalf("ensure topic: %v", err)
	}
	t.Logf("[%s] EnsureTopics 完成: %s", time.Now().Format("15:04:05.000"), topic)
	evt, err := NewEvent("it.delayed", "key-2", map[string]string{"late": "true"})
	if err != nil {
		t.Fatalf("new event: %v", err)
	}

	got := make(chan Event, 16)
	go func() {
		_ = b.Subscribe(ctx, topic, group, func(_ context.Context, e Event) error {
			select {
			case got <- e:
			default:
			}
			return nil
		})
	}()
	go func() {
		_ = dq.Start(ctx, 500*time.Millisecond)
	}()

	time.Sleep(2 * time.Second) // 订阅端就绪
	t.Logf("[%s] 订阅端就绪，预热 topic", time.Now().Format("15:04:05.000"))
	warm, _ := NewEvent("it.warmup", "warm", map[string]string{"warm": "1"})
	if err := b.Publish(ctx, topic, warm); err != nil {
		t.Fatalf("warmup publish: %v", err)
	}
	t.Logf("[%s] warmup 已发, ZSet=%v", time.Now().Format("15:04:05.000"),
		func() []string { m, _ := rdb.ZRange(ctx, delayKeyPrefix+topic, 0, -1).Result(); return m }())
	if err := dq.PublishDelay(ctx, topic, evt, 2*time.Second); err != nil {
		t.Fatalf("publish delay: %v", err)
	}
	t.Logf("[%s] 延迟消息已 ZAdd (2s)", time.Now().Format("15:04:05.000"))

	deadline := time.Now().Add(itTimeout)
	for {
		select {
		case e := <-got:
			t.Logf("[%s] 收到 event_id=%s type=%s", time.Now().Format("15:04:05.000"), e.EventID, e.EventType)
			if e.EventID == evt.EventID {
				return // 延迟回投按预期到达
			}
		case <-time.After(time.Until(deadline)):
			m, _ := rdb.ZRange(ctx, delayKeyPrefix+topic, 0, -1).Result()
			t.Fatalf("10s 内未收到延迟回投, 残留 ZSet=%v", m)
		}
	}
}
