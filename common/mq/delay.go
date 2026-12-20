package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
)

// 延迟队列 Redis key：cpay:delay:{topic}（member=信封 JSON，score=到期毫秒）
const delayKeyPrefix = "cpay:delay:"

// popDueScript 原子取出到期成员（返回成员本身，不是计数！）：
// ZRANGEBYSCORE + ZREM 必须原子，否则多实例并发会重复回投
var popDueScript = redis.NewScript(`
local items = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, 100)
if #items > 0 then
	redis.call('ZREM', KEYS[1], unpack(items))
	return items
end
return {}
`)

// delayItem ZSet member 的实际存储结构（topic 随信封一起存，回投才知道去哪）
type delayItem struct {
	Topic string `json:"topic"`
	Event Event  `json:"event"`
}

// DelayQueue Redis ZSet 延迟队列（td_v3 §4.3 DelayQueue）
// 语义：到期后重新 Publish 回原 topic —— 消费路径唯一，callback 退避重试等统一走它
type DelayQueue struct {
	rdb    redis.UniversalClient
	broker *Broker
}

func NewDelayQueue(rdb redis.UniversalClient, broker *Broker) *DelayQueue {
	return &DelayQueue{rdb: rdb, broker: broker}
}

// PublishDelay 延迟投递：ZADD cpay:delay:{topic} score=到期毫秒
func (d *DelayQueue) PublishDelay(ctx context.Context, topic string, evt Event, delay time.Duration) error {
	topic = TopicName(topic)
	value, err := json.Marshal(delayItem{Topic: topic, Event: evt})
	if err != nil {
		return fmt.Errorf("marshal delay item: %w", err)
	}
	due := float64(time.Now().Add(delay).UnixMilli())
	if err := d.rdb.ZAdd(ctx, delayKeyPrefix+topic, redis.Z{Score: due, Member: value}).Err(); err != nil {
		return fmt.Errorf("zadd delay %s: %w", topic, err)
	}
	logx.Infof("[delay] ZADD %s due=%v event=%s", delayKeyPrefix+topic, due, evt.EventID)
	return nil
}

// Start 到期扫描循环（阻塞，ctx 取消退出）：每 interval 轮询一次，
// SCAN cpay:delay:* → Lua 原子取出到期信封 → 回投原 topic。
// 回投失败时信封已从 ZSet 移除 —— 兜底靠各消费方 DB 状态扫描（td_v3 §9.7），可接受。
func (d *DelayQueue) Start(ctx context.Context, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := d.popDue(ctx); err != nil {
				logx.Errorf("delay queue pop: %v", err)
			}
		}
	}
}

func (d *DelayQueue) popDue(ctx context.Context) error {
	now := fmt.Sprintf("%d", time.Now().UnixMilli())
	var cursor uint64
	for {
		keys, next, err := d.rdb.Scan(ctx, cursor, delayKeyPrefix+"*", 100).Result()
		if err != nil {
			return err
		}
		for _, key := range keys {
			members, err := popDueScript.Run(ctx, d.rdb, []string{key}, now).Result()
			if err != nil {
				logx.Errorf("delay pop %s: %v", key, err)
				continue
			}
			list, ok := members.([]interface{})
			logx.Infof("[delay] POP %s got=%d", key, len(list))
			if !ok || len(list) == 0 {
				continue
			}
			for _, m := range list {
				raw, ok2 := m.(string)
				if !ok2 {
					logx.Errorf("delay member 非字符串: %T", m)
					continue
				}
				var item delayItem
				if jErr := json.Unmarshal([]byte(raw), &item); jErr != nil {
					logx.Errorf("delay item decode: %v", jErr)
					continue
				}
				if pErr := d.broker.Publish(ctx, item.Topic, item.Event); pErr != nil {
					logx.Errorf("delay redeliver %s: %v", item.Topic, pErr)
					// 回投失败不丢：重新 ZADD 回队（score=now，下轮再试）
					_ = d.rdb.ZAdd(ctx, key, redis.Z{Score: float64(time.Now().UnixMilli()), Member: raw}).Err()
				}
			}
		}
		if next == 0 {
			return nil
		}
		cursor = next
	}
}
