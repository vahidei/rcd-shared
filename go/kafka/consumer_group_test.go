package kafka

import (
	"context"
	"testing"
	"time"
)

func testGroupConfig() ConsumerGroupConfig {
	return ConsumerGroupConfig{
		Config:  Config{SecurityProtocol: "PLAINTEXT"},
		Brokers: []string{"localhost:9092"},
		GroupID: "stream-router-group",
	}
}

func noopHandler(context.Context, []byte) error { return nil }

func TestGroupSuffixFor(t *testing.T) {
	tests := []struct {
		topic string
		want  string
	}{
		{topic: "cast.subscriptions.upserted", want: "cast_subscriptions_upserted"},
		{topic: "cast.deleted", want: "cast_deleted"},
		{topic: "cast-channels-upserted", want: "cast_channels_upserted"},
		{topic: "dispatch/websocket", want: "dispatch_websocket"},
		{topic: "already_snake_case", want: "already_snake_case"},
		{topic: "with..double", want: "with_double"},
		{topic: ".leading.and.trailing.", want: "leading_and_trailing"},
		{topic: "MixedCase.Topic", want: "MixedCase_Topic"},
		{topic: "", want: ""},
		{topic: "...", want: ""},
	}

	for _, test := range tests {
		if got := GroupSuffixFor(test.topic); got != test.want {
			t.Errorf("GroupSuffixFor(%q) = %q, want %q", test.topic, got, test.want)
		}
	}
}

func TestBuildGroupID(t *testing.T) {
	tests := []struct {
		base   string
		suffix string
		want   string
	}{
		{base: "consumer-group", suffix: "cast_deleted", want: "consumer-group_cast_deleted"},
		{base: "consumer-group", suffix: "", want: "consumer-group"},
		{base: "", suffix: "cast_deleted", want: "cast_deleted"},
		{base: "", suffix: "", want: ""},
	}

	for _, test := range tests {
		if got := BuildGroupID(test.base, test.suffix); got != test.want {
			t.Errorf("BuildGroupID(%q, %q) = %q, want %q", test.base, test.suffix, got, test.want)
		}
	}
}

func TestConsumeDerivesTheGroupSuffixFromTheTopic(t *testing.T) {
	spec := Consume("cast.channels.deleted", noopHandler)

	if spec.Topic != "cast.channels.deleted" {
		t.Errorf("Topic = %q, want %q", spec.Topic, "cast.channels.deleted")
	}
	if spec.GroupIDSuffix != "cast_channels_deleted" {
		t.Errorf("GroupIDSuffix = %q, want %q", spec.GroupIDSuffix, "cast_channels_deleted")
	}
	if spec.Handler == nil {
		t.Error("Handler must be set")
	}
}

func TestConsumeWithGroupKeepsTheExplicitSuffix(t *testing.T) {
	spec := ConsumeWithGroup("shared.control", "token_manager", noopHandler)

	if spec.GroupIDSuffix != "token_manager" {
		t.Errorf("GroupIDSuffix = %q, want %q", spec.GroupIDSuffix, "token_manager")
	}
	if spec.Topic != "shared.control" {
		t.Errorf("Topic = %q, want %q", spec.Topic, "shared.control")
	}
}

func TestConsumerGroupConfigWithDefaults(t *testing.T) {
	cfg := ConsumerGroupConfig{}.withDefaults()

	if cfg.MinBytes != DefaultMinBytes {
		t.Errorf("MinBytes = %d, want %d", cfg.MinBytes, DefaultMinBytes)
	}
	if cfg.MaxBytes != DefaultMaxBytes {
		t.Errorf("MaxBytes = %d, want %d", cfg.MaxBytes, DefaultMaxBytes)
	}
	if cfg.MaxWait != DefaultMaxWait {
		t.Errorf("MaxWait = %s, want %s", cfg.MaxWait, DefaultMaxWait)
	}
	if cfg.CommitInterval != DefaultCommitInterval {
		t.Errorf("CommitInterval = %s, want %s", cfg.CommitInterval, DefaultCommitInterval)
	}

	overridden := ConsumerGroupConfig{
		MinBytes:       1024,
		MaxBytes:       2048,
		MaxWait:        time.Second,
		CommitInterval: 5 * time.Second,
	}.withDefaults()

	if overridden.MinBytes != 1024 || overridden.MaxBytes != 2048 {
		t.Errorf("explicit byte limits were overwritten: %+v", overridden)
	}
	if overridden.MaxWait != time.Second || overridden.CommitInterval != 5*time.Second {
		t.Errorf("explicit durations were overwritten: %+v", overridden)
	}

	negative := ConsumerGroupConfig{CommitInterval: -time.Second}.withDefaults()
	if negative.CommitInterval != DefaultCommitInterval {
		t.Errorf("negative CommitInterval = %s, want %s", negative.CommitInterval, DefaultCommitInterval)
	}
}


func TestNewTopicConsumerResolvesTheGroupID(t *testing.T) {
	tests := []struct {
		name string
		spec ConsumerSpec
		want string
	}{
		{
			name: "base group id plus derived suffix",
			spec: Consume("cast.deleted", noopHandler),
			want: "stream-router-group_cast_deleted",
		},
		{
			name: "base group id plus explicit suffix",
			spec: ConsumeWithGroup("cast.deleted", "cast_events", noopHandler),
			want: "stream-router-group_cast_events",
		},
		{
			name: "explicit group id replaces the derived one",
			spec: ConsumerSpec{Topic: "cast.deleted", GroupIDSuffix: "ignored", GroupID: "custom-group", Handler: noopHandler},
			want: "custom-group",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			consumer, err := NewTopicConsumer(testGroupConfig(), test.spec, nil, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			defer func() { _ = consumer.Close() }()

			if consumer.GroupID() != test.want {
				t.Errorf("GroupID() = %q, want %q", consumer.GroupID(), test.want)
			}
			if consumer.Topic() != test.spec.Topic {
				t.Errorf("Topic() = %q, want %q", consumer.Topic(), test.spec.Topic)
			}
		})
	}
}

func TestNewTopicConsumerAppliesTuning(t *testing.T) {
	spec := Consume("cast.deleted", noopHandler)
	spec.MinBytes = 512
	spec.MaxBytes = 4096
	spec.MaxWait = 3 * time.Second

	consumer, err := NewTopicConsumer(testGroupConfig(), spec, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = consumer.Close() }()

	readerCfg := consumer.consumer.reader.Config()
	if readerCfg.MinBytes != 512 || readerCfg.MaxBytes != 4096 || readerCfg.MaxWait != 3*time.Second {
		t.Errorf("reader config does not use the spec tuning: %+v", readerCfg)
	}
	if readerCfg.Topic != "cast.deleted" {
		t.Errorf("reader topic = %q, want %q", readerCfg.Topic, "cast.deleted")
	}
	if readerCfg.CommitInterval != 0 {
		t.Errorf("CommitInterval = %s, want manual commits", readerCfg.CommitInterval)
	}
	if !consumer.manualCommit {
		t.Error("manualCommit must be true when CommitInterval is 0")
	}

	autoCommitSpec := Consume("cast.deleted", noopHandler)
	autoCommitSpec.CommitInterval = 2 * time.Second

	autoCommitConsumer, err := NewTopicConsumer(testGroupConfig(), autoCommitSpec, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = autoCommitConsumer.Close() }()

	if autoCommitConsumer.manualCommit {
		t.Error("manualCommit must be false when the spec sets a CommitInterval")
	}
}

func TestNewTopicConsumerRejectsInvalidSpecs(t *testing.T) {
	tests := []struct {
		name string
		spec ConsumerSpec
	}{
		{name: "empty topic", spec: Consume("", noopHandler)},
		{name: "nil handler", spec: Consume("cast.deleted", nil)},
		{name: "no consumer group", spec: ConsumerSpec{Topic: "cast.deleted", Handler: noopHandler}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewTopicConsumer(testGroupConfig(), test.spec, nil, nil); err == nil {
				t.Fatal("expected an error, got nil")
			}
		})
	}
}

func TestNewConsumerGroupWiresEverySpec(t *testing.T) {
	group, err := NewConsumerGroup(testGroupConfig(), nil, nil,
		Consume("cast.deleted", noopHandler),
		Consume("cast.channels.deleted", noopHandler),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = group.Close() }()

	topics := group.Topics()
	if len(topics) != 2 || topics[0] != "cast.deleted" || topics[1] != "cast.channels.deleted" {
		t.Errorf("Topics() = %v, want [cast.deleted cast.channels.deleted]", topics)
	}

	groupIDs := make(map[string]bool)
	for _, consumer := range group.Consumers() {
		groupIDs[consumer.GroupID()] = true
	}
	for _, want := range []string{
		"stream-router-group_cast_deleted",
		"stream-router-group_cast_channels_deleted",
	} {
		if !groupIDs[want] {
			t.Errorf("group id %q is missing from %v", want, groupIDs)
		}
	}

	// Closing twice must not fail and must release the readers.
	if err := group.Close(); err != nil {
		t.Errorf("first Close() returned an error: %v", err)
	}
	if err := group.Close(); err != nil {
		t.Errorf("second Close() returned an error: %v", err)
	}
}

func TestNewConsumerGroupValidatesSpecs(t *testing.T) {
	tests := []struct {
		name  string
		specs []ConsumerSpec
	}{
		{name: "no specs"},
		{name: "empty topic", specs: []ConsumerSpec{Consume("", noopHandler)}},
		{name: "nil handler", specs: []ConsumerSpec{Consume("cast.deleted", nil)}},
		{
			name: "duplicate topic",
			specs: []ConsumerSpec{
				Consume("cast.deleted", noopHandler),
				ConsumeWithGroup("cast.deleted", "other_group", noopHandler),
			},
		},
		{
			name: "duplicate group",
			specs: []ConsumerSpec{
				ConsumeWithGroup("cast.deleted", "same_group", noopHandler),
				ConsumeWithGroup("cast.channels.deleted", "same_group", noopHandler),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			group, err := NewConsumerGroup(testGroupConfig(), nil, nil, test.specs...)
			if err == nil {
				_ = group.Close()
				t.Fatal("expected an error, got nil")
			}
		})
	}
}

func TestConsumerGroupRunStopsOnCanceledContext(t *testing.T) {
	group, err := NewConsumerGroup(testGroupConfig(), nil, nil, Consume("cast.deleted", noopHandler))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		group.Run(ctx)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the context was canceled")
	}
}

func TestTopicConsumerRunStopsWhenClosed(t *testing.T) {
	consumer, err := NewTopicConsumer(testGroupConfig(), Consume("cast.deleted", noopHandler), nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := consumer.Close(); err != nil {
		t.Fatalf("unexpected close error: %v", err)
	}

	done := make(chan struct{})
	go func() {
		consumer.Run(context.Background())
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the consumer was closed")
	}
}
