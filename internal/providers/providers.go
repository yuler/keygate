package providers

import "fmt"

type Provider string

const (
	DeepSeek  Provider = "deepseek"
	Ark       Provider = "ark"
	DashScope Provider = "dashscope"
)

type Info struct {
	ID          Provider `json:"id"`
	Name        string   `json:"name"`
	BaseURL     string   `json:"base_url"`
	Description string   `json:"description"`
}

var All = []Info{
	{
		ID:          DeepSeek,
		Name:        "DeepSeek",
		BaseURL:     "https://api.deepseek.com",
		Description: "DeepSeek OpenAI-compatible API (Bearer)",
	},
	{
		ID:          Ark,
		Name:        "Volcengine Ark / 豆包",
		BaseURL:     "https://ark.cn-beijing.volces.com/api/v3",
		Description: "ByteDance Volcengine Ark OpenAI-compatible API (Bearer)",
	},
	{
		ID:          DashScope,
		Name:        "Aliyun DashScope / 百炼",
		BaseURL:     "https://dashscope.aliyuncs.com/compatible-mode/v1",
		Description: "Alibaba DashScope OpenAI-compatible API (Bearer)",
	},
}

func Valid(p string) bool {
	switch Provider(p) {
	case DeepSeek, Ark, DashScope:
		return true
	default:
		return false
	}
}

func BaseURL(p string) (string, error) {
	for _, info := range All {
		if string(info.ID) == p {
			return info.BaseURL, nil
		}
	}
	return "", fmt.Errorf("unknown provider %q", p)
}

func Get(p string) (Info, error) {
	for _, info := range All {
		if string(info.ID) == p {
			return info, nil
		}
	}
	return Info{}, fmt.Errorf("unknown provider %q", p)
}
