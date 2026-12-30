package telegram

type Update struct {
	UpdateID                int64                    `json:"update_id"`
	Message                 *Message                 `json:"message"`
	EditedMessage           *Message                 `json:"edited_message"`
	BusinessConnection      *BusinessConnection      `json:"business_connection"`
	BusinessMessage         *Message                 `json:"business_message"`
	EditedBusinessMessage   *Message                 `json:"edited_business_message"`
	DeletedBusinessMessages *DeletedBusinessMessages `json:"deleted_business_messages"`
}

type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type Message struct {
	MessageID            int64  `json:"message_id"`
	From                 *User  `json:"from"`
	Chat                 Chat   `json:"chat"`
	Text                 string `json:"text"`
	Caption              string `json:"caption"`
	BusinessConnectionID string `json:"business_connection_id"`
}

type BusinessConnection struct {
	ID        string `json:"id"`
	IsEnabled bool   `json:"is_enabled"`
	Rights    struct {
		CanReply bool `json:"can_reply"`
	} `json:"rights"`
}

type DeletedBusinessMessages struct {
	BusinessConnectionID string  `json:"business_connection_id"`
	Chat                 Chat    `json:"chat"`
	MessageIDs           []int64 `json:"message_ids"`
}

type SendMessageParams struct {
	ChatID                int64  `json:"chat_id"`
	Text                  string `json:"text"`
	ParseMode             string `json:"parse_mode,omitempty"`
	BusinessConnectionID  string `json:"business_connection_id,omitempty"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview,omitempty"`
}

type WebhookInfo struct {
	URL                string   `json:"url"`
	AllowedUpdates     []string `json:"allowed_updates"`
	PendingUpdateCount int      `json:"pending_update_count"`
	LastErrorDate      int64    `json:"last_error_date"`
	LastErrorMessage   string   `json:"last_error_message"`
}

type APIStatus struct {
	Available bool
	HTTPCode  int
	Error     string
	IP        string
	Time      float64
	ProxyUsed string
}