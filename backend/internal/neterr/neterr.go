// Package neterr перетворює сирі мережеві помилки Go.
package neterr

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
)

// IsNetwork повідомляє.
func IsNetwork(err error) bool {
	if err == nil {
		return false
	}

	var netErr net.Error
	var dnsErr *net.DNSError

	switch {
	case errors.As(err, &dnsErr):
		return true
	case errors.As(err, &netErr) && netErr.Timeout():
		return true
	case isConnRefused(err):
		return true
	case errors.Is(err, context.DeadlineExceeded):
		return true
	}
	return Transient(err)
}

// Friendly перетворює err на людське повідомлення українською, якщо розпізнає мережеву проблему.
func Friendly(err error, what string) error {
	if err == nil {
		return nil
	}

	var netErr net.Error
	var dnsErr *net.DNSError

	switch {
	case errors.As(err, &dnsErr):
		return errors.New("Не вдалося " + what + ": сервер не знайдено (помилка DNS). " +
			"Перевір інтернет-з'єднання або спробуй змінити DNS-сервер (наприклад, на 1.1.1.1) у налаштуваннях Windows.")

	case errors.As(err, &netErr) && netErr.Timeout():
		return errors.New("Не вдалося " + what + ": сервер не відповів вчасно (тайм-аут з'єднання). " +
			"Перевір інтернет, вимкни VPN/проксі, якщо він увімкнений, і спробуй ще раз.")

	case isConnRefused(err):
		return errors.New("Не вдалося " + what + ": сервер відмовив у з'єднанні. " +
			"Можливо, він тимчасово недоступний, або з'єднання блокує фаєрвол/антивірус.")

	case isCertificate(err):
		return errors.New("Не вдалося " + what + ": помилка перевірки безпечного з'єднання (сертифікат). " +
			"Перевір, що системний час і дата виставлені правильно, і що антивірус не підміняє SSL-сертифікати.")

	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("Не вдалося " + what + ": запит зайняв надто багато часу і був перерваний. " +
			"Перевір інтернет-з'єднання та спробуй ще раз.")

	case Transient(err):
		return errors.New("Не вдалося " + what + ": з'єднання з сервером перервалося. " +
			"Це тимчасовий збій мережі — спробуй ще раз.")
	}

	return err
}

// isCertificate перевіряє, що TLS-з'єднання не пройшло перевірку сертифіката.
func isCertificate(err error) bool {
	var verifyErr *tls.CertificateVerificationError
	var authorityErr x509.UnknownAuthorityError
	var invalidErr x509.CertificateInvalidError
	var hostErr x509.HostnameError
	return errors.As(err, &verifyErr) || errors.As(err, &authorityErr) || errors.As(err, &invalidErr) || errors.As(err, &hostErr)
}
