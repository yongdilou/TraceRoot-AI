package runtimetrace

import "testing"

func TestCanonicalHTTPRouteNormalizesGinAndOpenTelemetryTemplates(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"/orders/{order_id}", "/orders/{order_id}"},
		{"/orders/:order_id", "/orders/{order_id}"},
		{"/files/*filepath", "/files/{filepath}"},
		{"/", "/"},
	}
	for _, test := range cases {
		t.Run(test.input, func(t *testing.T) {
			got, ok := CanonicalHTTPRoute(test.input)
			if !ok || got != test.want {
				t.Fatalf("CanonicalHTTPRoute(%q) = %q, %v; want %q, true", test.input, got, ok, test.want)
			}
		})
	}
}

func TestCanonicalHTTPRouteRejectsRawURLsAndMalformedTemplates(t *testing.T) {
	for _, input := range []string{
		"", "orders/{id}", "/orders?id=1", "/orders#fragment",
		"/orders/{id", "/orders/{id}/suffix}", "/files/*filepath/extra",
		"/orders//{id}", "/orders/:bad-name",
	} {
		if got, ok := CanonicalHTTPRoute(input); ok {
			t.Errorf("CanonicalHTTPRoute(%q) unexpectedly accepted as %q", input, got)
		}
	}
}
