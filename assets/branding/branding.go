// Package branding embeds the kaze logo files the app draws itself.
package branding

import _ "embed"

// Lockup is the approved folded K and outlined "kaze" wordmark as SVG paths
// (see README.md in this directory).
//
//go:embed kaze-lockup.svg
var Lockup []byte

// MarkSmall is the K redrawn for 20 px and under: a deeper fold and a wider
// gap between the arms.
//
//go:embed kaze-mark-16.svg
var MarkSmall []byte

// ClaudeLogo, OpenAILogo and GrokLogo are the agents' marks, white on transparent,
// 96x96 (see agents/SOURCES.txt); kaze tints them when it draws them.
//
//go:embed agents/claude-96.png
var ClaudeLogo []byte

//go:embed agents/openai-96.png
var OpenAILogo []byte

//go:embed agents/grok-96.png
var GrokLogo []byte
