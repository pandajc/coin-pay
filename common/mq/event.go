// Package mq 消息基础设施（td_v3 §4.3）
//   - Kafka Broker（segmentio/kafka-go，at-least-once，handler 成功才手动 commit）
//   - Redis ZSet 延迟队列（到期回投原 topic，消费路径唯一）
//
// 消息信封为两队列共用 schema；key 为业务单号（单实体有序）。
package mq

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"time"
)

// Event 跨服务消息信封
type Event struct {
	EventID    string          `json:"event_id"`             // 全局唯一，消费端据此幂等
	EventType  string          `json:"event_type"`           // 如 payment.confirmed / wallet.address.created
	OccurredAt time.Time       `json:"occurred_at"`          // 业务发生时间
	TraceID    string          `json:"trace_id,omitempty"`   // 链路追踪（可选）
	Key        string          `json:"key,omitempty"`        // Kafka 分区 key（业务单号）
	Payload    json.RawMessage `json:"payload"`              // 业务负载
}

// NewEvent 构造信封；payload 为任意可 JSON 序列化的业务负载
func NewEvent(eventType, key string, payload any) (Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("marshal payload: %w", err)
	}
	return Event{
		EventID:    fmt.Sprintf("evt_%d_%04d", time.Now().UnixNano(), rand.Intn(10000)),
		EventType:  eventType,
		OccurredAt: time.Now(),
		Key:        key,
		Payload:    raw,
	}, nil
}

// Marshal 序列化信封（Kafka value / ZSet member）
func (e Event) Marshal() ([]byte, error) {
	return json.Marshal(e)
}

// DecodePayload 反序列化业务负载到调用方结构体
func (e Event) DecodePayload(v any) error {
	return json.Unmarshal(e.Payload, v)
}

// DecodeEvent 反序列化信封（消费侧）
func DecodeEvent(b []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(b, &e); err != nil {
		return Event{}, fmt.Errorf("decode event: %w", err)
	}
	return e, nil
}
