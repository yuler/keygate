package usage

import "strings"

type Pricer struct {
	PromptPerM     float64
	CompletionPerM float64
}

func (p Pricer) Estimate(model string, promptTokens, completionTokens int64) float64 {
	pp, cp := p.ratesForModel(model)
	return float64(promptTokens)/1_000_000*pp + float64(completionTokens)/1_000_000*cp
}

func (p Pricer) ratesForModel(model string) (prompt, completion float64) {
	prompt = p.PromptPerM
	completion = p.CompletionPerM
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "deepseek-chat"), strings.Contains(m, "deepseek-v3"):
		return 0.14, 0.28
	case strings.Contains(m, "deepseek-reasoner"), strings.Contains(m, "deepseek-r1"):
		return 0.55, 2.19
	case strings.Contains(m, "doubao"), strings.Contains(m, "ep-"):
		return 0.80, 2.00
	case strings.Contains(m, "qwen-turbo"), strings.Contains(m, "qwen-plus"):
		return 0.80, 2.00
	case strings.Contains(m, "qwen-max"):
		return 2.40, 9.60
	default:
		return prompt, completion
	}
}
