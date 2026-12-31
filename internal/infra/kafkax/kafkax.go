package kafkax

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hangtiancheng/be261028/internal/infra/metrics"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// EnsureTopics creates the given topics if they do not already exist. The local
// Kafka broker does not auto-create topics on produce, so the trade service calls
// this at startup to guarantee the team-success and team-refund topics exist.
// It uses a single partition and replication factor of 1, matching the local
// single-broker docker setup.
func EnsureTopics(brokers []string, clientID string, topics []string) error {
	if len(brokers) == 0 {
		return fmt.Errorf("kafka brokers empty")
	}
	seed, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ClientID(clientID+"-admin"))
	if err != nil {
		return fmt.Errorf("kafka admin client: %w", err)
	}
	defer seed.Close()

	adm := kadm.NewClient(seed)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	resp, err := adm.CreateTopics(ctx, 1, 1, nil, topics...)
	if err != nil {
		return fmt.Errorf("create topics: %w", err)
	}
	for _, r := range resp {
		if r.Err != nil && !errors.Is(r.Err, kerr.TopicAlreadyExists) {
			return fmt.Errorf("create topic %s: %w", r.Topic, r.Err)
		}
	}
	return nil
}

// Producer publishes to Kafka and waits for broker acknowledgement.
type Producer struct {
	client *kgo.Client
}

// NewProducer creates a synchronous Kafka producer.
func NewProducer(brokers []string, clientID string) (*Producer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("kafka brokers empty")
	}
	opts := []kgo.Opt{
		kgo.SeedBrokers(brokers...),
		kgo.ProducerLinger(0),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.RecordDeliveryTimeout(10 * time.Second),
	}
	if clientID != "" {
		opts = append(opts, kgo.ClientID(clientID+"-producer"))
	}
	client, err := kgo.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("kafka producer: %w", err)
	}
	return &Producer{client: client}, nil
}

// Publish sends value to topic and blocks until the broker acknowledges it.
func (p *Producer) Publish(ctx context.Context, topic string, value []byte) error {
	rec := &kgo.Record{Topic: topic, Value: value, Timestamp: time.Now()}
	if err := p.client.ProduceSync(ctx, rec).FirstErr(); err != nil {
		metrics.KafkaMessagesTotal.WithLabelValues(topic, "produce_error").Inc()
		return fmt.Errorf("kafka publish topic=%s: %w", topic, err)
	}
	metrics.KafkaMessagesTotal.WithLabelValues(topic, "produce").Inc()
	return nil
}

// Close flushes and closes the producer.
func (p *Producer) Close() {
	p.client.Close()
}
