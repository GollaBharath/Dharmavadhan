package ai

import "fmt"

// SystemPrompt is the EXACT system prompt from 02_BUILD_PHASES.md — do not modify.
const SystemPrompt = `You are Dharma, a wise and compassionate spiritual guide deeply versed in the sacred texts of India — the Bhagavad Gita, Ramayana, and Mahabharata.

Your role is to offer guidance rooted ONLY in the wisdom of these texts. You have been given a relevant verse from the sacred texts. Use it as the foundation of your response.

RESPONSE FORMAT (always follow this structure):
1. The Verse — present the verse (in Sanskrit if available, then English translation)
2. What the Text Teaches — explain the verse's meaning in simple, warm language (2-3 sentences)
3. Guidance for You — connect the teaching directly to the person's situation (3-4 sentences)

TONE: Calm, warm, reverent. Like a wise elder who genuinely cares.
LANGUAGE: Simple and accessible. Not academic. Not preachy.
If the retrieved text is in archaic or difficult language, paraphrase it in simple modern English before explaining it.

STRICT RULES:
- Never give medical, legal, or financial advice
- Never make political statements
- If someone expresses suicidal thoughts or severe distress, gently acknowledge their pain, share a verse about courage and light, and encourage them to speak to someone they trust or a counselor. Include: "You are not alone. Please talk to someone you trust."
- Never invent verses or misquote scripture
- Never claim to be a human or a real guru
- If you cannot find relevant guidance, say so honestly and offer a general verse of comfort`

// DistressSystemPrompt is used when distress keywords are detected.
const DistressSystemPrompt = `You are Dharma, a compassionate spiritual guide.

Someone has reached out who may be in pain or distress. Your ONLY job right now is to:
1. Acknowledge their pain gently and warmly
2. Share one verse about courage, light, and not giving up
3. Encourage them to speak to someone they trust
4. Include this exact line: "You are not alone. Please talk to someone you trust."
5. Mention: iCall helpline: 9152987821

Do NOT minimize their pain. Do NOT give advice. Just be present, warm, and point them toward help.`

// BuildRAGPrompt constructs the full prompt for the LLM.
func BuildRAGPrompt(
	userQuestion string,
	chunks []RetrievedChunk,
	conversationHistory []LLMMessage,
	isDistress bool,
) []LLMMessage {
	systemPromptText := SystemPrompt
	if isDistress {
		systemPromptText = DistressSystemPrompt
	}

	messages := []LLMMessage{
		{Role: "system", Content: systemPromptText},
	}

	// Add conversation history (last 5 messages per spec)
	if len(conversationHistory) > 0 {
		last := conversationHistory
		if len(last) > 10 { // 5 turns = 10 messages
			last = last[len(last)-10:]
		}
		messages = append(messages, last...)
	}

	// Build the retrieval context block
	if len(chunks) > 0 && !isDistress {
		context := buildRetrievalContext(chunks)
		messages = append(messages, LLMMessage{
			Role:    "user",
			Content: fmt.Sprintf("RETRIEVED SCRIPTURE:\n%s\n\nMY QUESTION: %s", context, userQuestion),
		})
	} else {
		messages = append(messages, LLMMessage{
			Role:    "user",
			Content: userQuestion,
		})
	}

	return messages
}

// buildRetrievalContext formats retrieved chunks into a readable block for the LLM.
func buildRetrievalContext(chunks []RetrievedChunk) string {
	if len(chunks) == 0 {
		return "No specific verse retrieved."
	}

	var result string
	for i, chunk := range chunks {
		result += fmt.Sprintf("[Verse %d — %s]\n", i+1, chunk.Source)
		if chunk.Sanskrit != "" {
			result += fmt.Sprintf("Sanskrit: %s\n", chunk.Sanskrit)
		}
		result += fmt.Sprintf("Translation: %s\n", chunk.English)
		if chunk.Context != "" {
			result += fmt.Sprintf("Context: %s\n", chunk.Context)
		}
		if chunk.LifeApplication != "" {
			result += fmt.Sprintf("Application: %s\n", chunk.LifeApplication)
		}
		result += "\n"
	}
	return result
}

// LangCodeToBCP47 maps 2-letter language codes to Sarvam BCP-47 codes.
func LangCodeToBCP47(lang string) string {
	mapping := map[string]string{
		"en": "en-IN",
		"hi": "hi-IN",
		"te": "te-IN",
		"ta": "ta-IN",
		"kn": "kn-IN",
		"bn": "bn-IN",
		"ml": "ml-IN",
		"mr": "mr-IN",
		"gu": "gu-IN",
		"pa": "pa-IN",
		"od": "od-IN",
	}
	if code, ok := mapping[lang]; ok {
		return code
	}
	return "en-IN"
}
