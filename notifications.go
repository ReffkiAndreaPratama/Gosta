package gosta

import "time"

// NotificationsTable.
const NotificationsTable = "notifications"

// Notifiable is implemented by notifiable entities.
type Notifiable interface {
	NotifiableID() string
	RouteEmail() string
}

// Notification.
type Notification interface {
	Channels() []string // "mail", "database"
	ToMail(n Notifiable) Mail
	ToDatabase(n Notifiable) any
	Name() string
}

// SendNotification sends to notifiable.
func SendNotification(db *Database, mailer Mailer, n Notifiable, notif Notification) error {
	for _, ch := range notif.Channels() {
		switch ch {
		case "mail":
			if email := n.RouteEmail(); email != "" {
				m := notif.ToMail(n)
				m.To = []string{email}
				if err := mailer.Send(m); err != nil {
					return err
				}
			}
		case "database":
			db.CreateTable(NotificationsTable)
			ts := time.Now().Format("2006-01-02 15:04:05")
			db.Insert(NotificationsTable, Row{
				"id":            RandomToken(16),
				"type":          notif.Name(),
				"notifiable_id": n.NotifiableID(),
				"data":          jsonString(notif.ToDatabase(n)),
				"read_at":       nil,
				"created_at":    ts,
				"updated_at":    ts,
			})
		}
	}
	return nil
}

// UnreadNotifications returns unread DB notifications for notifiable.
func UnreadNotifications(db *Database, notifiableID string) []Row {
	db.CreateTable(NotificationsTable)
	var out []Row
	for _, r := range db.TableRows(NotificationsTable) {
		nid, _ := r["notifiable_id"].(string)
		readAt := r["read_at"]
		if nid == notifiableID && readAt == nil {
			out = append(out, r)
		}
	}
	return out
}

// MarkNotificationRead.
func MarkNotificationRead(db *Database, id string) {
	db.UpdateWhere(NotificationsTable, "id", id, Row{"read_at": time.Now().Format("2006-01-02 15:04:05")})
}

// UnreadCount.
func UnreadCount(db *Database, notifiableID string) int {
	return len(UnreadNotifications(db, notifiableID))
}
