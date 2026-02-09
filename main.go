package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
	"github.com/sashabaranov/go-openai"
)

// BotPersonality represents a single bot with its own personality and settings
type BotPersonality struct {
	Name         string `json:"name"`
	AvatarURL    string `json:"avatar_url"`
	Trigger      string `json:"trigger"`
	SystemPrompt string `json:"system_prompt"`
}

// BotContext holds the conversation context for a specific bot in a specific channel
type BotContext struct {
	History      []openai.ChatCompletionMessage
	MessageCount int
	LastResponse time.Time
}

var (
	botToken           string                                  // Discord bot token
	webhookURL         string                                  // Discord webhook URL
	modelName          string                                  // AI model name
	aiClient           *openai.Client                          // LM Studio client
	startTime          time.Time                               // bot start time
	maxMessages        int                               = 8   // Auto-clear after this many messages
	botID              string                                  // bot's user ID
	activeChannels     map[string]bool                         // tracks which channels the bot is active in
	botPersonalities   []BotPersonality                        // all bot personalities
	botContexts        map[string]map[string]*BotContext       // channelID -> botName -> context
	webhookBotNames    map[string]bool                         // tracks messages sent by our webhook bots
	lastBotResponders  map[string]string                       // channelID -> last bot name that responded
	responseMutex      sync.Mutex                              // prevents multiple simultaneous responses
	messageProcessing  map[string]bool                         // tracks which messages are being processed
	debateResponseProb float64                           = 0.7 // probability a bot responds to another bot's message
	minResponseDelay   time.Duration                     = 2 * time.Second
	maxResponseDelay   time.Duration                     = 5 * time.Second
	botCooldown        time.Duration                     = 3 * time.Second
	aiRequestSemaphore chan struct{}                           // limits concurrent AI requests to prevent model reloading
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	botToken = os.Getenv("BOT_TOKEN")
	webhookURL = os.Getenv("WEBHOOK_URL")
	lmStudioURL := os.Getenv("LM_STUDIO_URL")
	modelName = os.Getenv("MODEL_NAME")

	if botToken == "" {
		log.Fatal("BOT_TOKEN is required")
	}
	if webhookURL == "" {
		log.Fatal("WEBHOOK_URL is required - please create a webhook in your Discord channel")
	}
	if lmStudioURL == "" {
		lmStudioURL = "http://127.0.0.1:1234/v1"
	}
	
	// For LM Studio, use empty string to always use whatever model is loaded
	// This prevents constant model switching/reloading
	if modelName == "" {
		log.Println("MODEL_NAME not set - will use whatever model is loaded in LM Studio")
	} else {
		log.Printf("MODEL_NAME set to: %s - WARNING: This MUST exactly match what's loaded in LM Studio or it will keep reloading!", modelName)
		log.Println("TIP: Leave MODEL_NAME empty to auto-use whatever model is loaded in LM Studio")
	}

	log.Printf("Configuration:")
	log.Printf("  LM Studio URL: %s", lmStudioURL)
	log.Printf("  Model Name: '%s' (empty = use loaded model)", modelName)
	log.Printf("  Webhook URL: %s", webhookURL[:50]+"...")

	// Load bot personalities from JSON file
	if err := loadBotPersonalities(); err != nil {
		log.Fatal("Error loading bot personalities:", err)
	}

	log.Printf("Loaded %d bot personalities:", len(botPersonalities))
	for _, bot := range botPersonalities {
		log.Printf("  - %s (trigger: %s)", bot.Name, bot.Trigger)
	}

	// Initialize LM Studio client
	config := openai.DefaultConfig("lm-studio")
	config.BaseURL = lmStudioURL
	aiClient = openai.NewClientWithConfig(config)

	// Record start time
	startTime = time.Now()

	// Initialize maps
	activeChannels = make(map[string]bool)
	botContexts = make(map[string]map[string]*BotContext)
	webhookBotNames = make(map[string]bool)
	lastBotResponders = make(map[string]string)
	messageProcessing = make(map[string]bool)
	
	// Initialize AI request semaphore - only 1 concurrent request to prevent model reloading
	aiRequestSemaphore = make(chan struct{}, 1)

	// Register all bot names
	for _, bot := range botPersonalities {
		webhookBotNames[bot.Name] = true
	}

	// Seed random number generator
	rand.Seed(time.Now().UnixNano())

	// Create Discord session
	dg, err := discordgo.New("Bot " + botToken)
	if err != nil {
		log.Fatal("Error creating Discord session:", err)
	}

	// Register message handler
	dg.AddHandler(messageCreate)

	// Set intent to receive message events
	dg.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentsDirectMessages | discordgo.IntentsMessageContent

	// Open connection
	err = dg.Open()
	if err != nil {
		log.Fatal("Error opening connection:", err)
	}
	defer dg.Close()

	user, err := dg.User("@me")
	if err != nil {
		log.Fatal("Error getting user info:", err)
	}
	botID = user.ID

	log.Printf("Bot controller is now running as %s#%s", user.Username, user.Discriminator)
	log.Printf("Using AI model: %s", modelName)
	log.Println("DEBATE MODE ENABLED")
	log.Println("All bots will actively debate and try to convince each other!")
	log.Println("\nAvailable commands:")
	log.Println("  !debate <topic> - Start a debate on any topic (all bots join)")
	log.Println("  !stop - Stop the debate")
	log.Println("  !bots - List all bot personalities")
	log.Println("\nActive personalities:")
	for _, bot := range botPersonalities {
		log.Printf("  - %s", bot.Name)
	}
	log.Printf("\nDebate settings:")
	log.Printf("  - Response probability: %.0f%%", debateResponseProb*100)
	log.Printf("  - Bot cooldown: %v", botCooldown)
	log.Printf("Start time: %s", startTime.Format(time.RFC3339))
	log.Println("Press CTRL-C to exit")

	// Wait for interrupt signal
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc
}

func loadBotPersonalities() error {
	data, err := os.ReadFile("bots.json")
	if err != nil {
		return fmt.Errorf("failed to read bots.json: %w", err)
	}

	if err := json.Unmarshal(data, &botPersonalities); err != nil {
		return fmt.Errorf("failed to parse bots.json: %w", err)
	}

	if len(botPersonalities) == 0 {
		return fmt.Errorf("no bot personalities defined in bots.json")
	}

	return nil
}

func messageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	// Ignore messages from before bot started
	if m.Timestamp.Before(startTime) {
		return
	}

	// Ignore messages from this bot controller
	if m.Author.ID == botID {
		return
	}

	content := strings.TrimSpace(m.Content)

	// Check for debate start command
	if strings.HasPrefix(content, "!debate ") {
		topic := strings.TrimSpace(strings.TrimPrefix(content, "!debate"))
		if topic == "" {
			_, _ = s.ChannelMessageSend(m.ChannelID, "Please provide a debate topic! Example: `!debate universal healthcare`")
			return
		}

		activeChannels[m.ChannelID] = true
		botContexts[m.ChannelID] = make(map[string]*BotContext)

		// Initialize all bots for this channel
		for i := range botPersonalities {
			botContexts[m.ChannelID][botPersonalities[i].Name] = &BotContext{
				History: []openai.ChatCompletionMessage{
					{
						Role:    openai.ChatMessageRoleSystem,
						Content: botPersonalities[i].SystemPrompt,
					},
				},
				MessageCount: 0,
				LastResponse: time.Time{},
			}
		}

		_, err := s.ChannelMessageSend(m.ChannelID, fmt.Sprintf("**DEBATE STARTED: %s**\n\nAll %d personalities are now active!", topic, len(botPersonalities)))
		if err != nil {
			log.Printf("Error sending message: %v", err)
		}
		log.Printf("Debate started in channel %s: %s", m.ChannelID, topic)

		// Trigger initial responses from 2-3 random bots
		go func() {
			time.Sleep(2 * time.Second)
			numInitial := 2 + rand.Intn(2) // 2-3 bots
			shuffled := make([]BotPersonality, len(botPersonalities))
			copy(shuffled, botPersonalities)
			rand.Shuffle(len(shuffled), func(i, j int) {
				shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
			})

			for i := 0; i < numInitial && i < len(shuffled); i++ {
				bot := shuffled[i]
				go triggerBotResponse(s, m.ChannelID, &bot, topic, "")
				time.Sleep(time.Duration(2+rand.Intn(3)) * time.Second)
			}
		}()
		return
	}

	// Check for stop command
	if content == "!stop" {
		if activeChannels[m.ChannelID] {
			delete(activeChannels, m.ChannelID)
			delete(botContexts, m.ChannelID)
			delete(lastBotResponders, m.ChannelID)
			_, err := s.ChannelMessageSend(m.ChannelID, "Debate ended. All bots deactivated.")
			if err != nil {
				log.Printf("Error sending message: %v", err)
			}
			log.Printf("Debate ended in channel: %s", m.ChannelID)
		}
		return
	}

	// Check for bots list command
	if content == "!bots" {
		response := "**Active Bots:**\n"
		for _, bot := range botPersonalities {
			response += fmt.Sprintf("• **%s** - %s\n", bot.Name, strings.Split(bot.SystemPrompt, ".")[0])
		}
		_, err := s.ChannelMessageSend(m.ChannelID, response)
		if err != nil {
			log.Printf("Error sending message: %v", err)
		}
		return
	}

	// Only process messages in active debate channels
	if !activeChannels[m.ChannelID] {
		return
	}

	// Check if message is from one of our webhook bots
	isWebhookBot := webhookBotNames[m.Author.Username]

	// Prevent processing the same message multiple times
	messageKey := fmt.Sprintf("%s-%s", m.ChannelID, m.ID)
	responseMutex.Lock()
	if messageProcessing[messageKey] {
		responseMutex.Unlock()
		return
	}
	messageProcessing[messageKey] = true
	responseMutex.Unlock()

	// Clean up processing flag after a delay
	go func() {
		time.Sleep(30 * time.Second)
		responseMutex.Lock()
		delete(messageProcessing, messageKey)
		responseMutex.Unlock()
	}()

	log.Printf("[%s] Message from %s: %s", m.ChannelID, m.Author.Username, content)

	// Determine which bots should respond
	var respondingBots []*BotPersonality

	if isWebhookBot {
		// Another bot spoke - other bots may want to respond
		speakingBotName := m.Author.Username

		// Find bots that can respond (not the one that just spoke, not on cooldown)
		for i := range botPersonalities {
			bot := &botPersonalities[i]

			// Skip the bot that just spoke
			if bot.Name == speakingBotName {
				continue
			}

			// Check cooldown
			ctx := botContexts[m.ChannelID][bot.Name]
			if ctx != nil && time.Since(ctx.LastResponse) < botCooldown {
				continue
			}

			// Random chance to respond
			if rand.Float64() < debateResponseProb {
				respondingBots = append(respondingBots, bot)
			}
		}

		// Limit to 1-3 bots responding at once
		maxResponders := 1 + rand.Intn(3)
		if len(respondingBots) > maxResponders {
			rand.Shuffle(len(respondingBots), func(i, j int) {
				respondingBots[i], respondingBots[j] = respondingBots[j], respondingBots[i]
			})
			respondingBots = respondingBots[:maxResponders]
		}
	} else {
		// Human message - pick 1-2 bots to respond
		numResponders := 1 + rand.Intn(2)

		// Shuffle bots and pick first N
		shuffled := make([]*BotPersonality, len(botPersonalities))
		for i := range botPersonalities {
			shuffled[i] = &botPersonalities[i]
		}
		rand.Shuffle(len(shuffled), func(i, j int) {
			shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		})

		for i := 0; i < numResponders && i < len(shuffled); i++ {
			respondingBots = append(respondingBots, shuffled[i])
		}
	}

	// Trigger responses from selected bots
	for i, bot := range respondingBots {
		// Stagger responses - increased delays to give LM Studio time to process each request
		delay := minResponseDelay + time.Duration(rand.Int63n(int64(maxResponseDelay-minResponseDelay)))
		delay += time.Duration(i) * 3 * time.Second // Additional 3 second delay for each subsequent bot

		go func(b *BotPersonality, d time.Duration) {
			time.Sleep(d)
			triggerBotResponse(s, m.ChannelID, b, content, m.Author.Username)
		}(bot, delay)
	}
}

func triggerBotResponse(s *discordgo.Session, channelID string, bot *BotPersonality, messageContent string, authorName string) {
	responseMutex.Lock()

	// Double-check channel is still active
	if !activeChannels[channelID] {
		responseMutex.Unlock()
		return
	}

	// Get or create bot context
	if botContexts[channelID] == nil {
		botContexts[channelID] = make(map[string]*BotContext)
	}

	context := botContexts[channelID][bot.Name]
	if context == nil {
		context = &BotContext{
			History: []openai.ChatCompletionMessage{
				{
					Role:    openai.ChatMessageRoleSystem,
					Content: bot.SystemPrompt,
				},
			},
			MessageCount: 0,
			LastResponse: time.Time{},
		}
		botContexts[channelID][bot.Name] = context
	}

	// Check cooldown again (race condition protection)
	if time.Since(context.LastResponse) < botCooldown {
		responseMutex.Unlock()
		return
	}

	// Mark this bot as responding
	context.LastResponse = time.Now()
	responseMutex.Unlock()

	// Auto-clear if message count exceeds limit
	if context.MessageCount >= maxMessages {
		context.History = []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: bot.SystemPrompt,
			},
		}
		context.MessageCount = 0
		log.Printf("[%s] Auto-cleared context for %s", channelID, bot.Name)
	}

	// Build context-aware prompt
	var promptPrefix string
	if authorName != "" {
		if webhookBotNames[authorName] {
			promptPrefix = fmt.Sprintf("%s just said: \"%s\"\n\nRespond to this, challenge their view, or add your perspective. Keep it conversational and try to convince them.", authorName, messageContent)
		} else {
			promptPrefix = fmt.Sprintf("%s (a human) asked: \"%s\"\n\nGive your honest opinion from your political perspective.", authorName, messageContent)
		}
	} else {
		promptPrefix = fmt.Sprintf("Debate topic: \"%s\"\n\nGive your opening statement on this topic from your political perspective.", messageContent)
	}

	// Add to history
	context.History = append(context.History, openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: promptPrefix,
	})

	// Show typing indicator
	_ = s.ChannelTyping(channelID)

	// Generate AI response
	response, err := generateAIResponse(context.History)
	if err != nil {
		log.Printf("[%s] Error generating response for %s: %v", channelID, bot.Name, err)
		// Remove failed message from history
		if len(context.History) > 1 {
			context.History = context.History[:len(context.History)-1]
		}
		responseMutex.Lock()
		context.LastResponse = time.Time{} // Reset cooldown on error
		responseMutex.Unlock()
		return
	}

	// Add assistant response to history
	context.History = append(context.History, openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleAssistant,
		Content: response,
	})
	context.MessageCount++

	// Send via webhook
	err = sendWebhookMessage(bot.Name, bot.AvatarURL, response)
	if err != nil {
		log.Printf("[%s] Error sending webhook for %s: %v", channelID, bot.Name, err)
		responseMutex.Lock()
		context.LastResponse = time.Time{} // Reset cooldown on error
		responseMutex.Unlock()
		return
	}

	log.Printf("[%s] %s responded: %s", channelID, bot.Name, response)
}

func generateAIResponse(history []openai.ChatCompletionMessage) (string, error) {
	// Acquire semaphore to ensure only 1 AI request at a time (prevents model reloading in LM Studio)
	aiRequestSemaphore <- struct{}{}
	defer func() { <-aiRequestSemaphore }()

	// Use a longer timeout to prevent disconnections during prompt processing
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Validate conversation history
	if len(history) == 0 {
		return "", fmt.Errorf("conversation history is empty")
	}

	log.Printf("Generating AI response with model: %s (history length: %d)", modelName, len(history))

	req := openai.ChatCompletionRequest{
		Model:       modelName,
		Messages:    history,
		MaxTokens:   500,
		Temperature: 0.7,
	}

	resp, err := aiClient.CreateChatCompletion(ctx, req)
	if err != nil {
		return "", fmt.Errorf("failed to generate completion: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no completion choices returned")
	}

	response := strings.TrimSpace(resp.Choices[0].Message.Content)

	// Remove thinking blocks (text between <think> and </think> tags)
	thinkRegex := regexp.MustCompile(`(?s)<think>.*?</think>`)
	response = thinkRegex.ReplaceAllString(response, "")
	response = strings.TrimSpace(response)

	if response == "" {
		return "I'm not sure how to respond to that.", nil
	}

	return response, nil
}

func sendWebhookMessage(username, avatarURL, content string) error {
	// Truncate if exceeds Discord limit
	if len(content) > 2000 {
		content = content[:1997] + "..."
	}

	payload := map[string]interface{}{
		"content":    content,
		"username":   username,
		"avatar_url": avatarURL,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook payload: %w", err)
	}

	resp, err := http.Post(webhookURL, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to send webhook request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("webhook returned status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}
