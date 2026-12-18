package controllers

import (
	"testing"
	"time"
)

func TestWeekStartIsMonday(t *testing.T) {
	// a Wednesday
	got := weekStart(time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestWeekStartOnAMondayIsThatDay(t *testing.T) {
	got := weekStart(time.Date(2026, 12, 7, 23, 59, 0, 0, time.UTC))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestWeekStartOnASundayIsTheMondayBefore(t *testing.T) {
	// Go's week starts on Sunday; a weekly budget read on Sunday evening must still
	// belong to the week that began six days earlier
	got := weekStart(time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestWeekStartIsInUTC(t *testing.T) {
	zone := time.FixedZone("elsewhere", 11*3600)
	got := weekStart(time.Date(2026, 12, 8, 9, 0, 0, 0, zone))
	want := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("weekStart = %s, want %s", got, want)
	}
}

func TestGrantNameChangesWithTheRole(t *testing.T) {
	reader := grantName("chainee-project-reader", "mary")
	maintainer := grantName("chainee-project-maintainer", "mary")
	if reader == maintainer {
		t.Fatal("both roles produce the same binding, so a demotion would keep its powers")
	}
	if reader != "chainee-reader-mary" || maintainer != "chainee-maintainer-mary" {
		t.Errorf("names = %q, %q", reader, maintainer)
	}
}

func TestDailyLimitIsTheWeeklyAmountOverSeven(t *testing.T) {
	// a weekly budget is enforced as a daily bucket of amount/7: the gateway has
	// no week unit, and a budget spendable in an hour is not a budget
	weekly := int64(700_000)
	if got := dailyLimit(&weekly); got != 100_000 {
		t.Errorf("daily = %d, want 100000", got)
	}
	small := int64(3)
	if got := dailyLimit(&small); got != 1 {
		t.Errorf("daily = %d, want at least 1", got)
	}
	if got := dailyLimit(nil); got != 0 {
		t.Errorf("daily = %d, want 0 for unlimited", got)
	}
}

func TestLimitConfigRoundTrip(t *testing.T) {
	in := map[string]int64{"cid-a": 500, "cid-b": 7}
	out := parseLimitConfig(renderLimitConfig(in))
	if len(out) != len(in) || out["cid-a"] != 500 || out["cid-b"] != 7 {
		t.Errorf("round trip = %v, want %v", out, in)
	}
}

func TestParseLimitConfigSkipsTheCatchAll(t *testing.T) {
	cfg := "domain: agentgateway\ndescriptors:\n" +
		"  - key: x-chainee-project\n    rate_limit:\n      unit: day\n      requests_per_unit: 1000\n" +
		"  - key: x-chainee-project\n    value: \"cid\"\n    rate_limit:\n      unit: day\n      requests_per_unit: 5\n"
	out := parseLimitConfig(cfg)
	if len(out) != 1 || out["cid"] != 5 {
		t.Errorf("parsed = %v, want only cid=5", out)
	}
}

func TestScrapeLineParsesOnlyInputAndOutput(t *testing.T) {
	body := "# HELP x\n" +
		`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="output",chainee_project="c1"} 40` + "\n" +
		`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input",chainee_project="c1"} 100` + "\n" +
		`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input_cache_read",chainee_project="c1"} 999` + "\n" +
		`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input",chainee_project="c2"} 7` + "\n"
	if got := consumptionFor(body, "c1"); got != 140 {
		t.Errorf("consumption = %d, want 140 (input + output, no cache double count, only c1)", got)
	}
}
