package management

import "testing"

func TestParseCodexUsage(t *testing.T) {
	body := []byte(`{"rate_limit":{"primary_window":{"used_percent":99,"limit_window_seconds":18000,"reset_at":1797041087},"secondary_window":{"used_percent":47,"limit_window_seconds":604800,"reset_at":1797519442}}}`)
	got, errParse := parseCodexUsage(body)
	if errParse != nil {
		t.Fatalf("parse: %v", errParse)
	}
	buckets := got.Groups[0].Buckets
	if len(buckets) != 2 {
		t.Fatalf("expected 2 buckets, got %d", len(buckets))
	}
	if buckets[0].Window != "5h" || buckets[0].RemainingFraction < 0.0099 || buckets[0].RemainingFraction > 0.0101 || buckets[0].ResetTime != "2026-12-12T02:04:47Z" {
		t.Fatalf("unexpected 5h bucket: %+v", buckets[0])
	}
	if buckets[1].Window != "weekly" || buckets[1].RemainingFraction < 0.529 || buckets[1].RemainingFraction > 0.531 {
		t.Fatalf("unexpected weekly bucket: %+v", buckets[1])
	}
	if _, errParse = parseCodexUsage([]byte(`{"rate_limit":null}`)); errParse == nil {
		t.Fatal("expected error without weekly window")
	}
}
