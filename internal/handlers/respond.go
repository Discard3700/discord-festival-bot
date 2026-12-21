package handlers

import (
	"log"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// Discord rejects a whole message that breaks one of these limits, and the
// user only sees "The application did not respond".
// https://docs.discord.com/developers/resources/message#embed-object-embed-limits
const (
	maxDescription = 4096
	maxFields      = 25
	maxFieldName   = 256
	maxFieldValue  = 1024
	maxFieldsTotal = 5500 // of 6000 for the whole embed, leaving room for the title
)

const moreLine = "*…and more*"

// joinLines puts each line on its own row, ending with "…and more" where they
// don't all fit in limit. It counts bytes, which is never less than the
// characters Discord counts.
func joinLines(lines []string, limit int) string {
	all := strings.Join(lines, "\n")
	if len(all) <= limit {
		return all
	}
	var sb strings.Builder
	for _, line := range lines {
		if sb.Len()+len(line)+1+len(moreLine) > limit {
			break
		}
		sb.WriteString(line)
		sb.WriteByte('\n')
	}
	sb.WriteString(moreLine)
	return sb.String()
}

type lineGroup struct {
	name  string
	lines []string
}

// embedFields makes one embed field per group, within Discord's limits.
func embedFields(groups []lineGroup) []*discordgo.MessageEmbedField {
	if len(groups) > maxFields {
		groups = groups[:maxFields]
	}
	fields := make([]*discordgo.MessageEmbedField, len(groups))
	budget := maxFieldsTotal
	for n, g := range groups {
		// An even share of what's left, so short fields leave more for later ones.
		name := joinLines([]string{g.name}, maxFieldName)
		value := joinLines(g.lines, min(maxFieldValue, budget/(len(groups)-n)-len(name)))
		budget -= len(name) + len(value)
		fields[n] = &discordgo.MessageEmbedField{Name: name, Value: value}
	}
	return fields
}

func respond(s *discordgo.Session, i *discordgo.InteractionCreate, msg string) {
	send(s, i, &discordgo.InteractionResponseData{Content: msg})
}

func respondEmbed(s *discordgo.Session, i *discordgo.InteractionCreate, embed *discordgo.MessageEmbed) {
	send(s, i, &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}})
}

func send(s *discordgo.Session, i *discordgo.InteractionCreate, data *discordgo.InteractionResponseData) {
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: data,
	}); err != nil {
		log.Printf("respond: %v", err)
	}
}
