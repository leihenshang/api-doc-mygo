package loadtest

// 参数校验：只有落在固定范围里的整数才能启动，越界与非法值逐个报错。

import (
	"context"
	"errors"
	"testing"
)

func TestConfigValidateBoundaries(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want error
	}{
		{"并发下限 1", Config{Concurrency: 1, StopBy: StopByCount, Count: 1}, nil},
		{"并发上限 200", Config{Concurrency: 200, StopBy: StopByCount, Count: 1}, nil},
		{"并发 0", Config{Concurrency: 0, StopBy: StopByCount, Count: 1}, ErrConcurrency},
		{"并发 201", Config{Concurrency: 201, StopBy: StopByCount, Count: 1}, ErrConcurrency},
		{"并发负数", Config{Concurrency: -3, StopBy: StopByCount, Count: 1}, ErrConcurrency},

		{"次数下限 1", Config{Concurrency: 1, StopBy: StopByCount, Count: 1}, nil},
		{"次数上限 100 万", Config{Concurrency: 1, StopBy: StopByCount, Count: 1000000}, nil},
		{"次数 0", Config{Concurrency: 1, StopBy: StopByCount, Count: 0}, ErrCount},
		{"次数超上限", Config{Concurrency: 1, StopBy: StopByCount, Count: 1000001}, ErrCount},
		{"次数为负", Config{Concurrency: 1, StopBy: StopByCount, Count: -1}, ErrCount},

		{"时长下限 1 秒", Config{Concurrency: 1, StopBy: StopByDuration, DurationSec: 1}, nil},
		{"时长上限 3600 秒", Config{Concurrency: 1, StopBy: StopByDuration, DurationSec: 3600}, nil},
		{"时长 0", Config{Concurrency: 1, StopBy: StopByDuration, DurationSec: 0}, ErrDuration},
		{"时长为负", Config{Concurrency: 1, StopBy: StopByDuration, DurationSec: -5}, ErrDuration},
		{"时长 3601", Config{Concurrency: 1, StopBy: StopByDuration, DurationSec: 3601}, ErrDuration},

		{"未选停止方式", Config{Concurrency: 1}, ErrStopBy},
		{"停止方式未知", Config{Concurrency: 1, StopBy: "until"}, ErrStopBy},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.cfg.Validate()
			if !errors.Is(err, c.want) {
				t.Errorf("Validate() = %v，应为 %v", err, c.want)
			}
		})
	}
}

// TestConfigValidateIgnoresUnusedField 另一种停止方式的输入框没启用时不校验，
// 否则用户在「按次数」下填 0 秒会被拦下来。
func TestConfigValidateIgnoresUnusedField(t *testing.T) {
	if err := (Config{Concurrency: 5, StopBy: StopByCount, Count: 10, DurationSec: 0}).Validate(); err != nil {
		t.Errorf("按次数时秒数应被忽略，实际 %v", err)
	}
	if err := (Config{Concurrency: 5, StopBy: StopByDuration, DurationSec: 10, Count: 0}).Validate(); err != nil {
		t.Errorf("按时间时次数应被忽略，实际 %v", err)
	}
	// 未选中的那个设置写进记录时归 0。
	if got := (Config{StopBy: StopByCount, Count: 7, DurationSec: 30}).configured(); got.DurationSec != 0 || got.Count != 7 {
		t.Errorf("按次数的配置 = %+v", got)
	}
	if got := (Config{StopBy: StopByDuration, Count: 7, DurationSec: 30}).configured(); got.Count != 0 || got.DurationSec != 30 {
		t.Errorf("按时间的配置 = %+v", got)
	}
}

func TestStartRejectsInvalidConfig(t *testing.T) {
	if _, err := Start(Config{Concurrency: 0, StopBy: StopByCount, Count: 1}, func(ctx context.Context) Sample { return Sample{} }); !errors.Is(err, ErrConcurrency) {
		t.Errorf("Start 应校验参数，实际 %v", err)
	}
	if _, err := Start(Config{Concurrency: 1, StopBy: StopByCount, Count: 1}, nil); err == nil {
		t.Error("没有发送函数的 Start 应报错")
	}
}
