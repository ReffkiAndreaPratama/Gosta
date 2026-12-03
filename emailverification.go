package gosta

import "time"

// EmailVerificationTable.
const EmailVerificationTable = "email_verifications"

const verifyTTLSeconds = 86400

// MustVerifyEmail is implemented by models requiring email verification.
type MustVerifyEmail interface {
	Email() string
	EmailVerifiedAt() string
	HasVerifiedEmail() bool
}

// CreateVerification creates a verification token. Returns plaintext token.
func CreateVerification(db *Database, email string) string {
	db.CreateTable(EmailVerificationTable)
	token := RandomToken(32)
	hash := SHA256Hex([]byte(token))
	db.DeleteWhere(EmailVerificationTable, "email", email)
	db.Insert(EmailVerificationTable, Row{"email": email, "token": hash, "created_at": time.Now().Unix()})
	return token
}

// SendVerification sends a verification email. verifyURLBase + ?email=&token=.
func SendVerification(db *Database, mailer Mailer, email, verifyURLBase string) error {
	token := CreateVerification(db, email)
	link := verifyURLBase + "?email=" + URLEncode(email) + "&token=" + token
	return mailer.Send(Mail{To: []string{email}, Subject: "Verify your email", HTML: `<p>Verify your email:</p><p><a href="` + link + `">` + link + `</a></p>`})
}

// VerifyEmail verifies + consumes. Caller persists email_verified_at.
func VerifyEmail(db *Database, email, token string) bool {
	db.CreateTable(EmailVerificationTable)
	hash := SHA256Hex([]byte(token))
	for _, r := range db.TableRows(EmailVerificationTable) {
		emailMatch, _ := r["email"].(string)
		tokenMatch, _ := r["token"].(string)
		created, _ := toInt(r["created_at"])
		if emailMatch == email && tokenMatch == hash && time.Now().Unix()-int64(created) <= verifyTTLSeconds {
			db.DeleteWhere(EmailVerificationTable, "email", email)
			return true
		}
	}
	return false
}
