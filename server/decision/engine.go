package decision

import (
	"fmt"
	"log"
	"time"

	"auto-trader-ahh/mcp"
)

// Engine is the decision making engine that uses AI to make trading decisions
type Engine struct {
	client        mcp.AIClient
	promptBuilder *PromptBuilder
	validationCfg *ValidationConfig
	lang          Language
}

// NewEngine creates a new decision engine
func NewEngine(client mcp.AIClient, lang Language) *Engine {
	return &Engine{
		client:        client,
		promptBuilder: NewPromptBuilder(lang),
		validationCfg: DefaultValidationConfig(),
		lang:          lang,
	}
}

// SetValidationConfig sets custom validation configuration
func (e *Engine) SetValidationConfig(cfg *ValidationConfig) {
	e.validationCfg = cfg
}

// UpdateValidationFromContext updates validation config from context
func (e *Engine) UpdateValidationFromContext(ctx *Context) {
	e.validationCfg.AccountEquity = ctx.Account.TotalEquity
	e.validationCfg.BTCETHLeverage = ctx.BTCETHLeverage
	e.validationCfg.AltcoinLeverage = ctx.AltcoinLeverage
	e.validationCfg.BTCETHPosRatio = ctx.BTCETHPosRatio
	e.validationCfg.AltcoinPosRatio = ctx.AltcoinPosRatio
}

// MakeDecision calls the AI to make a trading decision
func (e *Engine) MakeDecision(ctx *Context) (*FullDecision, error) {
	// Update validation config from context
	e.UpdateValidationFromContext(ctx)

	// Set noise zone config on prompt builder from context
	if ctx.NoiseZoneLowerBound != 0 || ctx.NoiseZoneUpperBound != 0 {
		e.promptBuilder.SetNoiseZoneConfig(ctx.NoiseZoneLowerBound, ctx.NoiseZoneUpperBound)
	}

	// Build prompts
	systemPrompt := e.promptBuilder.BuildSystemPrompt()
	userPrompt := e.promptBuilder.BuildUserPrompt(ctx)

	// Call AI
	start := time.Now()

	req := &mcp.Request{
		Model: e.client.GetModel(),
		Messages: []mcp.Message{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.7,
		MaxTokens:   4096,
		Stream:      true,
	}

	log.Printf("[Decision] Requesting AI (streaming)... ")

	// Stream handler to accumulate chunks and print them
	var fullResponse string
	handler := func(chunk string) error {
		fullResponse += chunk
		// Optional: Print chunks to stdout if you want to see them as they come
		// log.Printf(chunk)
		return nil
	}

	responseObj, err := e.client.CallStream(req, handler)
	duration := time.Since(start)

	if err != nil {
		return nil, fmt.Errorf("AI call failed: %w", err)
	}

	// Use content from response object which is built from stream
	response := responseObj.Content

	log.Printf("Done in %v\n", duration)

	// Parse response
	fullDecision, parseErr := ParseFullDecisionResponse(response, e.validationCfg)
	if parseErr != nil {
		log.Printf("WARNING: Decision parsing/validation error: %v", parseErr)
		// Still return what we parsed, but with the error
	}

	// Fill in metadata
	fullDecision.SystemPrompt = systemPrompt
	fullDecision.UserPrompt = userPrompt
	fullDecision.RawResponse = response
	fullDecision.Timestamp = time.Now()
	fullDecision.AIRequestDurationMs = duration.Milliseconds()

	return fullDecision, parseErr
}

// FilterOpeningDecisions returns only opening decisions
func FilterOpeningDecisions(decisions []Decision) []Decision {
	var opening []Decision
	for _, d := range decisions {
		if IsOpeningAction(d.Action) {
			opening = append(opening, d)
		}
	}
	return opening
}

// FilterClosingDecisions returns only closing decisions
func FilterClosingDecisions(decisions []Decision) []Decision {
	var closing []Decision
	for _, d := range decisions {
		if IsClosingAction(d.Action) {
			closing = append(closing, d)
		}
	}
	return closing
}
