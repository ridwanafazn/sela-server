package conversation

type createConversationRequest struct {
	Title *string `json:"title" binding:"omitempty,max=200"`
}

type renameConversationRequest struct {
	Title string `json:"title" binding:"required,max=200"`
}

type sendMessageRequest struct {
	Content     string `json:"content" binding:"required,min=1,max=20000"`
	ReplaceFrom string `json:"replace_from" binding:"omitempty,uuid"`
}

type feedbackRequest struct {
	Helpful       *bool `json:"helpful" binding:"required"`
	SourceCorrect *bool `json:"source_correct"`
}
