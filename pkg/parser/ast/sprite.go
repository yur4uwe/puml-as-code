package ast

import "yur4uwe/pac/pkg/tokenizer"

type Sprite struct {
	BaseNode
	Name Ident // Literal doesn't include '$' but span does
	Body SpriteBody
}

// StatementNode implements [Statement].
func (s *Sprite) StatementNode() Statement {
	return s
}

var _ Statement = (*Sprite)(nil)

type SpriteBody interface {
	spriteBody()
}

type SpriteLiteral struct{
	Span tokenizer.SourceSpan // from { to }
	Rows []string
}

type SpriteSVG struct {
	Markup Ident // because it bundles span and literal
}

type SpriteEncoded struct {
	HeaderSpan tokenizer.SourceSpan
	Width      int
	Height     int
	GrayLevel  int
	Data       Ident
}

func (SpriteLiteral) spriteBody() {}
func (SpriteSVG) spriteBody() {}
func (SpriteEncoded) spriteBody() {}
