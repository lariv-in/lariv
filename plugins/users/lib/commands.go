package lib

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/lariv-in/lariv/core"
	cmdlib "github.com/lariv-in/lariv/plugins/commands/lib"
	"github.com/spf13/cobra"
)

func installCommands(app *core.App) error {
	create := &cobra.Command{
		Use:   "createsuperuser",
		Short: "Create a superuser account",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCreateSuperuser(cmd, app)
		},
	}
	create.Flags().String("name", "", "Name of the superuser")
	create.Flags().String("email", "", "Email of the superuser")
	create.Flags().String("phone", "", "Phone number of the superuser")
	create.Flags().String("password", "", "Password for the superuser")
	if err := markRequired(create, "name", "email", "phone", "password"); err != nil {
		return err
	}

	change := &cobra.Command{
		Use:   "changepassword",
		Short: "Change a user's password by email",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runChangePassword(cmd, app)
		},
	}
	change.Flags().String("email", "", "Email of the user")
	change.Flags().String("password", "", "New password")
	if err := markRequired(change, "email", "password"); err != nil {
		return err
	}

	revalidate := &cobra.Command{
		Use:   "revalidate_users",
		Short: "Re-parse and normalize all user email and phone fields",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRevalidate(cmd, app)
		},
	}

	for _, cmd := range []*cobra.Command{create, change, revalidate} {
		if err := cmdlib.Register(app, cmd); err != nil {
			return err
		}
	}
	return nil
}

func markRequired(cmd *cobra.Command, names ...string) error {
	for _, name := range names {
		if err := cmd.MarkFlagRequired(name); err != nil {
			return err
		}
	}
	return nil
}

func runCreateSuperuser(cmd *cobra.Command, app *core.App) error {
	name, err := cmd.Flags().GetString("name")
	if err != nil {
		return err
	}
	emailRaw, err := cmd.Flags().GetString("email")
	if err != nil {
		return err
	}
	phoneRaw, err := cmd.Flags().GetString("phone")
	if err != nil {
		return err
	}
	password, err := cmd.Flags().GetString("password")
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("name is required")
	}
	if password == "" {
		return errors.New("password is required")
	}
	email, err := normalizeEmail(emailRaw)
	if err != nil || email == nil {
		return errors.New("email is invalid")
	}
	phone, err := normalizePhone(phoneRaw)
	if err != nil || phone == "" {
		return errors.New("phone is invalid")
	}
	hash, salt, err := newPassword(password)
	if err != nil {
		return err
	}
	pool, err := database(app)
	if err != nil {
		return err
	}
	if _, err := insertUser(cmd.Context(), pool, app, newUser{
		Name:     name,
		Email:    email,
		Phone:    phone,
		Role:     RoleSuperuser,
		Timezone: DefaultTimezone(app),
		Password: hash,
		Salt:     salt,
	}); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Superuser %q (%s) created successfully.\n", name, *email)
	return err
}

func runChangePassword(cmd *cobra.Command, app *core.App) error {
	emailRaw, err := cmd.Flags().GetString("email")
	if err != nil {
		return err
	}
	password, err := cmd.Flags().GetString("password")
	if err != nil {
		return err
	}
	if password == "" {
		return errors.New("password is required")
	}
	email, err := normalizeEmail(emailRaw)
	if err != nil || email == nil {
		return errors.New("email is invalid")
	}
	pool, err := database(app)
	if err != nil {
		return err
	}
	user, err := findByEmail(cmd.Context(), pool, app, *email)
	if errors.Is(err, errNotFound) {
		return fmt.Errorf("failed to find user %s", *email)
	}
	if err != nil {
		return err
	}
	hash, salt, err := newPassword(password)
	if err != nil {
		return err
	}
	if err := setPassword(cmd.Context(), pool, app, user.ID, hash, salt); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Password updated for %s\n", *email)
	return err
}

// runRevalidate normalizes every user's email and phone in place, logging a
// warning and skipping individual rows that fail to parse or update.
func runRevalidate(cmd *cobra.Command, app *core.App) error {
	pool, err := database(app)
	if err != nil {
		return err
	}
	users, err := allUsers(cmd.Context(), pool, app)
	if err != nil {
		return err
	}
	total := len(users)
	updated := 0
	skipped := 0
	for _, user := range users {
		email, err := normalizeEmail(emailText(user.Email))
		if err != nil {
			slog.Warn("failed to parse user email during revalidation", "user_id", user.ID, "email", emailText(user.Email), "name", user.Name, "err", err)
			skipped++
			continue
		}
		phone := user.Phone
		if phone != "" {
			phone, err = normalizePhone(string(phone))
			if err != nil {
				slog.Warn("failed to parse user phone during revalidation", "user_id", user.ID, "phone", user.Phone, "name", user.Name, "err", err)
				skipped++
				continue
			}
		}
		if err := updateContact(cmd.Context(), pool, app, user.ID, email, phone); err != nil {
			slog.Warn("failed to save user during revalidation", "user_id", user.ID, "name", user.Name, "err", err)
			skipped++
			continue
		}
		updated++
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Revalidation complete. Total users: %d, updated: %d, skipped: %d\n", total, updated, skipped)
	return err
}
