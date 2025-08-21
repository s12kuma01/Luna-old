package commands

import (
	"fmt"
	"luna/interfaces"
	"luna/storage"

	"github.com/bwmarrin/discordgo"
)

func int64Ptr(v int64) *int64 {
	return &v
}

type ConfigCommand struct {
	Store interfaces.DataStore
	Log   interfaces.Logger
}

func (c *ConfigCommand) GetCommandDef() *discordgo.ApplicationCommand {
	return &discordgo.ApplicationCommand{
		Name:                     "config",
		Description:              "サーバー固有の設定を管理します",
		DefaultMemberPermissions: int64Ptr(discordgo.PermissionManageGuild),
		Options: []*discordgo.ApplicationCommandOption{
			{
				Name:        "logging",
				Description: "ログ出力チャンネルを設定します",
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Options: []*discordgo.ApplicationCommandOption{
					{Type: discordgo.ApplicationCommandOptionChannel, Name: "channel", Description: "ログを出力するチャンネル", Required: true, ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText}},
				},
			},
			{
				Name:        "temp-vc",
				Description: "一時ボイスチャンネル機能の設定",
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Options: []*discordgo.ApplicationCommandOption{
					{Type: discordgo.ApplicationCommandOptionChannel, Name: "lobby_channel", Description: "入室するとVCが作成されるロビーチャンネル", ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildVoice}, Required: true},
					{Type: discordgo.ApplicationCommandOptionChannel, Name: "category", Description: "一時VCが作成されるカテゴリ", ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildCategory}, Required: true},
				},
			},
			{
				Name:        "bump-reminder",
				Description: "BUMPリマインダー機能の設定",
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Options: []*discordgo.ApplicationCommandOption{
					{Type: discordgo.ApplicationCommandOptionBoolean, Name: "enable", Description: "機能を有効にするか", Required: true},
					{Type: discordgo.ApplicationCommandOptionChannel, Name: "channel", Description: "BUMPコマンドが実行されるチャンネル", Required: true, ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText}},
					{Type: discordgo.ApplicationCommandOptionRole, Name: "role", Description: "リマインド時にメンションするロール", Required: true},
				},
			},
			{
				Name:        "autorole",
				Description: "ユーザー参加時の自動ロール付与を設定します。",
				Type:        discordgo.ApplicationCommandOptionSubCommandGroup,
				Options: []*discordgo.ApplicationCommandOption{
					{
						Name:        "set",
						Description: "参加時に付与するロールを設定します。",
						Type:        discordgo.ApplicationCommandOptionSubCommand,
						Options: []*discordgo.ApplicationCommandOption{
							{
								Type:        discordgo.ApplicationCommandOptionRole,
								Name:        "role",
								Description: "付与するロール",
								Required:    true,
							},
						},
					},
					{
						Name:        "disable",
						Description: "自動ロール付与を無効にします。",
						Type:        discordgo.ApplicationCommandOptionSubCommand,
					},
					{
						Name:        "status",
						Description: "現在の設定状況を表示します。",
						Type:        discordgo.ApplicationCommandOptionSubCommand,
					},
				},
			},
			{
				Name:        "ticket",
				Description: "チケット作成パネルをこのチャンネルに設置します",
				Type:        discordgo.ApplicationCommandOptionSubCommand,
				Options: []*discordgo.ApplicationCommandOption{
					{Type: discordgo.ApplicationCommandOptionChannel, Name: "category", Description: "チケットが作成されるカテゴリ", ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildCategory}, Required: true},
					{Type: discordgo.ApplicationCommandOptionRole, Name: "staff_role", Description: "チケットに対応するスタッフのロール", Required: true},
				},
			},
		},
	}
}

func (c *ConfigCommand) Handle(s *discordgo.Session, i *discordgo.InteractionCreate) {
	subcommandGroup := i.ApplicationCommandData().Options[0]
	switch subcommandGroup.Name {
	case "logging":
		c.handleLoggingConfig(s, i, subcommandGroup.Options)
	case "temp-vc":
		c.handleTempVCConfig(s, i, subcommandGroup.Options)
	case "bump-reminder":
		c.handleBumpConfig(s, i, subcommandGroup.Options)
	case "autorole":
		c.handleAutoRole(s, i, subcommandGroup.Options)
	case "ticket":
		c.handleTicketConfig(s, i, subcommandGroup.Options)
	}
}

func (c *ConfigCommand) handleTicketConfig(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	categoryID := options[0].ChannelValue(s).ID
	staffRoleID := options[1].RoleValue(s, i.GuildID).ID

	config := storage.TicketConfig{
		PanelChannelID: i.ChannelID,
		CategoryID:     categoryID,
		StaffRoleID:    staffRoleID,
	}
	if err := c.Store.SaveConfig(i.GuildID, "ticket_config", &config); err != nil {
		c.Log.Error("チケット設定の保存に失敗", "error", err, "guildID", i.GuildID)
		s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: &discordgo.InteractionResponseData{Content: "❌ 設定の保存に失敗しました。", Flags: discordgo.MessageFlagsEphemeral}})
		return
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🎫 サポートチケット",
		Description: "お問い合わせやサポートが必要な場合は、下のボタンを押してチケットを作成してください。",
		Color:       0x5865F2,
	}
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{embed},
			Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "チケットを作成", Style: discordgo.SuccessButton, CustomID: CreateTicketButtonID, Emoji: &discordgo.ComponentEmoji{Name: "✉️"}},
			}}},
		},
	}); err != nil {
		c.Log.Error("Failed to send ticket panel", "error", err)
	}
}

func (c *ConfigCommand) handleLoggingConfig(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	var config storage.LogConfig
	config.ChannelID = options[0].ChannelValue(s).ID
	if err := c.Store.SaveConfig(i.GuildID, "log_config", &config); err != nil {
		c.Log.Error("ログ設定の保存に失敗", "error", err, "guildID", i.GuildID)
		return
	}
	content := fmt.Sprintf("✅ ログチャンネルを <#%s> に設定しました。", config.ChannelID)
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: &discordgo.InteractionResponseData{Content: content, Flags: discordgo.MessageFlagsEphemeral}}); err != nil {
		c.Log.Error("Failed to respond to interaction", "error", err)
	}
}

func (c *ConfigCommand) handleTempVCConfig(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	var config storage.TempVCConfig
	config.LobbyID = options[0].ChannelValue(s).ID
	config.CategoryID = options[1].ChannelValue(s).ID
	if err := c.Store.SaveConfig(i.GuildID, "temp_vc_config", &config); err != nil {
		c.Log.Error("一時VC設定の保存に失敗", "error", err, "guildID", i.GuildID)
		return
	}
	content := fmt.Sprintf(`✅ 一時VC設定を更新しました。
- ロビーチャンネル: <#%s>
- 作成先カテゴリ: <#%s>`, config.LobbyID, config.CategoryID)
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: &discordgo.InteractionResponseData{Content: content, Flags: discordgo.MessageFlagsEphemeral}}); err != nil {
		c.Log.Error("Failed to respond to interaction", "error", err)
	}
}

func (c *ConfigCommand) handleBumpConfig(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	var config storage.BumpConfig
	config.Reminder = options[0].BoolValue()
	config.ChannelID = options[1].ChannelValue(s).ID
	config.RoleID = options[2].RoleValue(s, i.GuildID).ID
	if err := c.Store.SaveConfig(i.GuildID, "bump_config", &config); err != nil {
		c.Log.Error("BUMPリマインダー設定の保存に失敗", "error", err, "guildID", i.GuildID)
		return
	}
	content := fmt.Sprintf(`✅ BUMPリマインダー設定を更新しました。
- 有効: %v
- チャンネル: <#%s>
- ロール: <@&%s>`, config.Reminder, config.ChannelID, config.RoleID)
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: &discordgo.InteractionResponseData{Content: content, Flags: discordgo.MessageFlagsEphemeral}}); err != nil {
		c.Log.Error("Failed to respond to interaction", "error", err)
	}
}

func (c *ConfigCommand) handleAutoRole(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	subcommand := options[0]
	switch subcommand.Name {
	case "set":
		c.handleAutoRoleSet(s, i, subcommand.Options)
	case "disable":
		c.handleAutoRoleDisable(s, i)
	case "status":
		c.handleAutoRoleStatus(s, i)
	}
}

func (c *ConfigCommand) handleAutoRoleSet(s *discordgo.Session, i *discordgo.InteractionCreate, options []*discordgo.ApplicationCommandInteractionDataOption) {
	role := options[0].RoleValue(s, i.GuildID)

	config := storage.AutoRoleConfig{
		Enabled: true,
		RoleID:  role.ID,
	}

	err := c.Store.SaveConfig(i.GuildID, "autorole_config", &config)
	if err != nil {
		c.Log.Error("Failed to save autorole config", "error", err)
		sendErrorResponse(s, i, "設定の保存に失敗しました。")
		return
	}

	embed := &discordgo.MessageEmbed{
		Title:       "✅ 設定を更新しました",
		Description: fmt.Sprintf("新しいメンバーには自動的に <@&%s> ロールが付与されます。", role.ID),
		Color:       0x77b255, // Green
	}
	sendEmbedResponse(s, i, embed)
}

func (c *ConfigCommand) handleAutoRoleDisable(s *discordgo.Session, i *discordgo.InteractionCreate) {
	config := storage.AutoRoleConfig{
		Enabled: false,
		RoleID:  "",
	}

	err := c.Store.SaveConfig(i.GuildID, "autorole_config", &config)
	if err != nil {
		c.Log.Error("Failed to disable autorole", "error", err)
		sendErrorResponse(s, i, "設定の無効化に失敗しました。")
		return
	}

	embed := &discordgo.MessageEmbed{
		Title:       "🗑️ 設定を無効化しました",
		Description: "自動ロール付与は現在無効です。",
		Color:       0xe74c3c, // Red
	}
	sendEmbedResponse(s, i, embed)
}

func (c *ConfigCommand) handleAutoRoleStatus(s *discordgo.Session, i *discordgo.InteractionCreate) {
	var config storage.AutoRoleConfig
	err := c.Store.GetConfig(i.GuildID, "autorole_config", &config)
	if err != nil {
		c.Log.Error("Failed to get autorole config", "error", err)
		sendErrorResponse(s, i, "設定の取得に失敗しました。")
		return
	}

	var description string
	if config.Enabled && config.RoleID != "" {
		description = fmt.Sprintf("現在、新しいメンバーには <@&%s> ロールが自動的に付与されます。", config.RoleID)
	} else {
		description = "自動ロール付与は現在無効です。"
	}

	embed := &discordgo.MessageEmbed{
		Title:       "⚙️ 自動ロール設定",
		Description: description,
		Color:       0x3498db, // Blue
	}
	sendEmbedResponse(s, i, embed)
}

func (c *ConfigCommand) HandleComponent(s *discordgo.Session, i *discordgo.InteractionCreate) {}
func (c *ConfigCommand) HandleModal(s *discordgo.Session, i *discordgo.InteractionCreate)     {}
func (c *ConfigCommand) GetComponentIDs() []string                                            { return []string{} }
func (c *ConfigCommand) GetCategory() string {
	return "管理"
}
