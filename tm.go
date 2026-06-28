package deepl

import "context"

// ListTranslationMemories lists the translation memories on the account.
func (c *Client) ListTranslationMemories(ctx context.Context) ([]TranslationMemory, error) {
	var w translationMemoryList
	if err := c.getJSON(ctx, "/v3/translation_memories", nil, &w); err != nil {
		return nil, err
	}
	return w.TranslationMemories, nil
}
