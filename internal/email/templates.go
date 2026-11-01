package email

import "fmt"

func ApplicationReceived(firstName, statusURL string) (string, string) {
	subject := "Заявка тренера получена"
	body := fmt.Sprintf(`Здравствуйте, %s!

Мы получили вашу заявку на роль тренера Padel AI.
Проверка обычно занимает до нескольких рабочих дней.

Статус заявки и загрузка документов доступны по персональной ссылке:
%s

Сохраните это письмо. Ссылка также открывается сразу после отправки формы.

С уважением,
команда Padel AI`, firstName, statusURL)
	return subject, body
}

func ApplicationRejected(firstName, reason string) (string, string) {
	subject := "Заявка тренера отклонена"
	body := fmt.Sprintf(`Здравствуйте, %s!

К сожалению, мы не можем одобрить заявку на роль тренера.

Причина: %s

Вы можете подать заявку повторно по персональной ссылке из письма о получении заявки.

С уважением,
команда Padel AI`, firstName, reason)
	return subject, body
}

func CoachInvite(firstName, inviteURL string, expiresAt string) (string, string) {
	subject := "Приглашение стать тренером Padel AI"
	body := fmt.Sprintf(`Здравствуйте, %s!

Ваша заявка одобрена. Создайте тренерский аккаунт по ссылке:

%s

Ссылка действует до %s и может быть использована только один раз.
Если вы уже зарегистрированы как студент, используйте этот отдельный аккаунт для тренерской работы.

С уважением,
команда Padel AI`, firstName, inviteURL, expiresAt)
	return subject, body
}
