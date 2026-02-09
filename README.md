# Autonomous Political Debate System

This Discord bot creates an autonomous debate arena where 8 AI personalities with different political viewpoints **continuously argue, challenge, and try to convince each other**. The bots respond to each other's messages automatically, creating dynamic, never-ending political debates!

## Features

- **🔥 Fully Autonomous Debates**: Bots respond to each other without human intervention
- **8 Political Personalities**: Far-left, centrist, far-right, libertarian, anarchist, green, techno-optimist, and religious conservative
- **Self-Sustaining Arguments**: Each bot tries to convince others of their worldview
- **Intelligent Response System**: Bots decide when to jump in based on probability and cooldowns
- **Webhook-Based**: Each bot appears with its own name and avatar
- **Scalable**: Easily add more personalities to the debate

## How It Works

1. You start a debate with a topic
2. 2-3 random bots give their opening statements
3. **Bots continuously respond to each other**, challenging viewpoints and arguing
4. Each bot has a 70% chance to respond to another bot's message
5. Cooldowns prevent spam (3 seconds between responses per bot)
6. 1-3 bots typically respond to each message, keeping debates lively
7. The debate continues until you stop it!

## Setup

1. **Configure Webhook URL**:
   - Go to your Discord server
   - Navigate to: Server Settings → Integrations → Webhooks
   - Click "New Webhook"
   - Copy the webhook URL
   - Add it to your `.env` file as `WEBHOOK_URL`

2. **Update Bot Token**:
   - Make sure your `BOT_TOKEN` is set in `.env`
   - This should be a Discord bot token from https://discord.com/developers/applications

3. **Configure LM Studio**:
   - Ensure LM Studio is running with your chosen model
   - Update `MODEL_NAME` in `.env` to match your loaded model

## Usage

### Start an Autonomous Debate
In any Discord channel, type:
```
!debate universal healthcare
```
Or any topic you want them to debate:
```
!debate Should we colonize Mars?
!debate capitalism vs socialism
!debate climate change solutions
!debate the role of government
```

**The bots will immediately start debating and continue autonomously!**

### Commands
- `!debate <topic>` - Start an autonomous debate (all 8 bots activate)
- `!stop` - End the debate
- `!bots` - List all bot personalities

### No Triggers Needed!
Unlike the old system, you **don't need to summon individual bots**. Once you start a debate, they all activate and respond to each other automatically!

## The Debaters

- **Far-Left Fred** - Socialist who attacks capitalism and argues for workers' rights
- **Centrist Carl** - Pragmatist who critiques extremes and seeks compromise  
- **Far-Right Rick** - Conservative nationalist defending tradition and free markets
- **Libertarian Larry** - Liberty advocate who opposes all government overreach
- **Anarchist Annie** - Radical who wants to abolish all authority structures
- **Green Greta** - Environmentalist who prioritizes climate above all else
- **Techno Tom** - Tech optimist who believes innovation solves everything
- **Religious Ruth** - Faith-based conservative arguing for traditional values

## Example Debate Flow

```
You: !debate Should healthcare be free?

Far-Left Fred: Healthcare is a human right! No one should die because they can't afford treatment. We need universal healthcare NOW.

Far-Right Rick: "Free" healthcare isn't free - taxpayers pay for it. Government-run healthcare leads to long wait times and lower quality. The free market provides better care.

Centrist Carl: Both extremes miss the point. We need a hybrid system - regulated private insurance with public options for those who need it.

Libertarian Larry: Neither of you gets it. Government involvement ruins everything. Let people choose their own healthcare and watch prices drop through competition.

Green Greta: While you argue about systems, people are dying from pollution-related illnesses. We need to address environmental health causes first!

[Debate continues autonomously...]
```

## Configuration

You can adjust debate behavior in [main.go](main.go):

- `debateResponseProb` (0.7) - Probability each bot responds to a message (70%)
- `botCooldown` (3 seconds) - Minimum time between responses per bot
- `minResponseDelay` (2 seconds) - Min delay before responding
- `maxResponseDelay` (5 seconds) - Max delay before responding
- `maxMessages` (8) - Messages before auto-clearing context

## Adding New Personalities

Edit [bots.json](bots.json) and add a new entry:

```json
{
  "name": "Your Bot Name",
  "avatar_url": "https://i.imgur.com/yourimage.png",
  "trigger": "!unused",
  "system_prompt": "You are 'Your Bot Name', a passionate debater. When others speak, you CHALLENGE their views and argue for [your position]. Keep responses 2-4 sentences. Your goal is to CONVINCE others."
}
```

**Key prompt tips for debate mode:**
- Use words like "CHALLENGE", "ATTACK", "CONVINCE" 
- Tell the bot to respond to others' arguments
- Keep it conversational (2-4 sentences)
- Give them a clear ideological position

## Why This Is Awesome

- **Endless Entertainment**: Debates continue indefinitely
- **Educational**: See multiple perspectives on any issue
- **Dynamic**: Each debate plays out differently
- **Low Maintenance**: Just start it and watch
- **Scalable**: Add more bots for more chaos!

## Tips

1. **Pick controversial topics** for the most heated debates
2. **Let it run** - bots get more engaged as context builds
3. **Jump in anytime** with your own messages - bots will respond to you too!
4. **Watch for alliances** - sometimes bots team up against others
5. **Adjust response probability** if debates are too slow/fast

## Troubleshooting

- **Bots not responding**: Check that webhook URL is correct in `.env`
- **Too many responses**: Lower `debateResponseProb` in code
- **Bots repeating themselves**: This is normal after many messages - they auto-clear context
- **One bot dominating**: Cooldowns should prevent this, but you can increase `botCooldown`

## Architecture

- Single Discord bot monitors all messages
- When a message appears, 1-3 bots probabilistically decide to respond
- Responses are staggered (2-5 second delays) for natural flow
- Each bot maintains separate conversation history
- Webhooks make bots appear as distinct users
- Mutex locks prevent race conditions

## License

Same as the main project.
