package coinank

// OIInterpretation represents the market interpretation of OI + Price changes
type OIInterpretation struct {
	Signal      string // BULLISH, BEARISH, REVERSAL_UP, REVERSAL_DOWN
	Description string
	Confidence  string // HIGH, MEDIUM, LOW
	Warning     string // Optional warning message
}
