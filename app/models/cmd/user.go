package cmd

import (
	"github.com/getfider/fider/app/models/dto"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
)

type BlockUser struct {
	UserID int
}

type UnblockUser struct {
	UserID int
}

// RotateUserSecurityStamp invalidates every auth token issued to the user
type RotateUserSecurityStamp struct {
	UserID int
}

type UntrustUser struct {
	UserID int
}

type RegenerateAPIKey struct {
	Result string
}

type DeleteUser struct {
	UserID int
}

type ChangeUserRole struct {
	UserID int
	Role   enum.Role
}

type ChangeUserEmail struct {
	UserID int
	Email  string
}

type UpdateCurrentUserSettings struct {
	Settings map[string]string
}

type RegisterUser struct {
	User *entity.User
}

type RegisterUserProvider struct {
	UserID       int
	ProviderName string
	ProviderUID  string
}

type UpdateCurrentUser struct {
	Name       string
	AvatarType enum.AvatarType
	Avatar     *dto.ImageUpload
}

type RotateAllUserSecurityStamps struct {}
