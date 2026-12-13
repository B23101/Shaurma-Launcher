// Package neterr перетворює сирі мережеві помилки Go.
package neterr

import (
	"context"
	"errors"
	"net"
	"strings"
)

// TrFunc — функція перекладу uk/en, як core.Callbacks.tr.
type TrFunc func(uk, en string) string

// Friendly перетворює err на людське повідомлення, якщо розпізнає мережеву проблему.
func Friendly(err error, tr TrFunc) error {
	if err == nil {
		return nil
	}

	var netErr net.Error
	var dnsErr *net.DNSError
	var opErr *net.OpError

	switch {
	case errors.As(err, &dnsErr):
		return errors.New(tr(
			"Не вдалося знайти сервер оновлень (помилка DNS). Перевір інтернет-з'єднання або спробуй змінити DNS-сервер (наприклад, на 1.1.1.1) у налаштуваннях Windows.",
			"Could not resolve the update server (DNS error). Check your internet connection, or try changing your DNS server (e.g. to 1.1.1.1) in Windows network settings.",
		))

	case errors.As(err, &netErr) && netErr.Timeout():
		return errors.New(tr(
			"Сервер оновлень не відповів вчасно (тайм-аут з'єднання). Перевір інтернет, вимкни VPN/проксі, якщо він увімкнений, і спробуй ще раз.",
			"The update server didn't respond in time (connection timeout). Check your internet connection, disable any VPN/proxy if enabled, and try again.",
		))

	case errors.As(err, &opErr) && strings.Contains(opErr.Err.Error(), "connection refused"):
		return errors.New(tr(
			"Сервер оновлень відмовив у з'єднанні. Можливо, він тимчасово недоступний, або з'єднання блокує фаєрвол/антивірус.",
			"The update server refused the connection. It may be temporarily down, or a firewall/antivirus is blocking it.",
		))

	case isCertificateErr(err):
		return errors.New(tr(
			"Помилка перевірки безпечного з'єднання (сертифікат). Перевір, що системний час і дата виставлені правильно, і що антивірус не підміняє SSL-сертифікати.",
			"Secure connection verification failed (certificate error). Check that your system clock/date is correct and that no antivirus is intercepting SSL certificates.",
		))

	case errors.Is(err, context.DeadlineExceeded):
		return errors.New(tr(
			"Запит зайняв надто багато часу і був перерваний. Перевір інтернет-з'єднання та спробуй ще раз.",
			"The request took too long and was cancelled. Check your internet connection and try again.",
		))

	case Transient(err):
		return errors.New(tr(
			"З'єднання з сервером перервалося. Це тимчасовий збій мережі — спробуй ще раз.",
			"The connection to the server was interrupted. This is a temporary network problem — try again.",
		))
	}

	return errors.New(Redact(Clean(err).Error()))
}

// bilingual — короткий хелпер.
func bilingual(uk, en string) string {
	return uk + " / " + en
}

// FriendlyPlain — те саме, що Friendly, але без перекладача.
func FriendlyPlain(err error) error {
	return Friendly(err, bilingual)
}

// isCertificateErr — збій перевірки TLS-сертифіката (повторювати марно).
func isCertificateErr(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "certificate") || strings.Contains(msg, "x509")
}
