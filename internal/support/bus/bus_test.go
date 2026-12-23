// 本文件（bus_test.go）：事件总线 broker 单元测试。
//
// truss: v2.1.0-alpha
package bus

import (
	"reflect"
	"testing"
)

func TestValidateTopic(t *testing.T) {
	for _, ok := range []string{"word.added", "ui/refresh", "a-b_c:d"} {
		if err := ValidateTopic(ok); err != nil {
			t.Errorf("合法 topic %q 被拒: %v", ok, err)
		}
	}
	for _, bad := range []string{"", " ", "a b", "a*", "a#", string(make([]byte, MaxTopicLen+1))} {
		if err := ValidateTopic(bad); err == nil {
			t.Errorf("非法 topic %q 应被拒", bad)
		}
	}
}

func TestBrokerSubscribeRetain(t *testing.T) {
	b := New()
	if err := b.Subscribe("b", "t"); err != nil {
		t.Fatal(err)
	}
	if err := b.Subscribe("a", "t"); err != nil {
		t.Fatal(err)
	}
	if err := b.Subscribe("a", "t"); err != nil {
		t.Fatal(err)
	}
	if got := b.Subscribers("t"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("订阅者应去重并排序: %v", got)
	}
	b.Retain(map[string]bool{"a": true})
	if got := b.Subscribers("t"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("Retain 应移除已卸载插件: %v", got)
	}
	b.Retain(map[string]bool{})
	if got := b.Subscribers("t"); len(got) != 0 {
		t.Fatalf("全部卸载后应无订阅: %v", got)
	}
}
