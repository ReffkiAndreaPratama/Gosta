package gosta

import "time"

// PasswordResetTable.
const PasswordResetTable = "password_resets"

const resetTTLSeconds = 3600

func nowUnix2() int64 { return time.Now().Unix() }

// CreateResetToken creates a reset token for email. Returns plaintext token.
func CreateResetToken(db *Database, email string) string {
	db.CreateTable(PasswordResetTable)
	token := RandomToken(32)
	hash := SHA256Hex([]byte(token))
	db.DeleteWhere(PasswordResetTable, "email", email)
	db.Insert(PasswordResetTable, Row{"email": email, "token": hash, "created_at": nowUnix2()})
	return token
}

// SendResetLink sends a reset email. linkBase + ?token=&email=.
func SendResetLink(db *Database, mailer Mailer, email, linkBase string) error {
	token := CreateResetToken(db, email)
	link := linkBase + "?token=" + token + "&email=" + URLEncode(email)
	mail := Mail{To: []string{email}, Subject: "Reset your password", HTML: `<p>Reset your password:</p><p><a href="` + link + `">` + link + `</a></p><p>Expires in 1 hour.</p>`}
	return mailer.Send(mail)
}

// VerifyResetToken verifies token for email.
func VerifyResetToken(db *Database, email, token string) bool {
	db.CreateTable(PasswordResetTable)
	hash := SHA256Hex([]byte(token))
	for _, r := range db.TableRows(PasswordResetTable) {
		emailMatch, _ := r["email"].(string)
		tokenMatch, _ := r["token"].(string)
		created, _ := toInt(r["created_at"])
		fresh := nowUnix2()-int64(created) <= resetTTLSeconds
		if emailMatch == email && tokenMatch == hash && fresh {
			return true
		}
	}
	return false
}

// ResetPassword verifies token, calls setPassword, consumes token.
func ResetPassword(db *Database, email, token, newPassword string, setPassword func(email, password string) error) error {
	if !VerifyResetToken(db, email, token) {
		return ErrInvalidToken
	}
	if err := setPassword(email, newPassword); err != nil {
		return err
	}
	db.DeleteWhere(PasswordResetTable, "email", email)
	return nil
}

// ErrInvalidToken.
var ErrInvalidToken = &InvalidTokenError{}

// InvalidTokenError.
type InvalidTokenError struct{}

func (e *InvalidTokenError) Error() string { return "invalid or expired token" }

// HashNewPassword hashes a new password.
func HashNewPassword(password string) string { return HashPassword(password) }
