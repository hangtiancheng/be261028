package rpc

import (
	"testing"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/types"
)

func TestNotifyConfigTransports(t *testing.T) {
	cases := []struct {
		name   string
		config *api.NotifyConfigVO
		valid  bool
	}{
		{"missing config", nil, false},
		{"unknown transport", &api.NotifyConfigVO{NotifyType: "UNKNOWN"}, false},
		{"Kafka uses the service topic", &api.NotifyConfigVO{NotifyType: types.NotifyTypeKafka}, true},
		{"HTTP without URL", &api.NotifyConfigVO{NotifyType: types.NotifyTypeHTTP}, false},
		{"HTTP with relative URL", &api.NotifyConfigVO{NotifyType: types.NotifyTypeHTTP, NotifyUrl: "/callback"}, false},
		{"HTTP with HTTPS URL", &api.NotifyConfigVO{NotifyType: types.NotifyTypeHTTP, NotifyUrl: "https://example.com/notify"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := validNotifyConfig(tc.config); got != tc.valid {
				t.Errorf("validNotifyConfig(%+v) = %t, want %t", tc.config, got, tc.valid)
			}
		})
	}
}
