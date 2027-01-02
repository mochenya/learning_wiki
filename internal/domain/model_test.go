package domain

import "testing"

func TestProblemError(t *testing.T) {
	cases := []struct {
		name string
		p    Problem
		want string
	}{
		{
			name: "全部字段非空",
			p:    Problem{Code: "INVALID_INPUT", Field: "limit", Message: "取值超限", Hint: "请检查字段和取值。"},
			want: "INVALID_INPUT limit: 取值超限 请检查字段和取值。",
		},
		{
			name: "缺少字段名",
			p:    Problem{Code: "INTERNAL_ERROR", Message: "请求未能完成", Hint: "写入失败后请先查询结果。"},
			want: "INTERNAL_ERROR: 请求未能完成 写入失败后请先查询结果。",
		},
		{
			name: "缺少修复提示",
			p:    Problem{Code: "NOT_FOUND", Field: "id", Message: "找不到指定登录会话"},
			want: "NOT_FOUND id: 找不到指定登录会话",
		},
		{
			name: "同时缺少字段名与提示",
			p:    Problem{Code: "CLI_ERROR", Message: "参数无效"},
			want: "CLI_ERROR: 参数无效",
		},
		{
			name: "仅包含错误码",
			p:    Problem{Code: "CLI_ERROR"},
			want: "CLI_ERROR",
		},
		{
			name: "仅包含消息",
			p:    Problem{Message: "操作失败"},
			want: "操作失败",
		},
		{
			name: "全空",
			p:    Problem{},
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.p.Error(); got != tc.want {
				t.Fatalf("Error() = %q, want %q", got, tc.want)
			}
		})
	}
}
