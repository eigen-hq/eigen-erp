package site

import "strings"

var providers = map[string]bool{}

func init() {
	for _, d := range strings.Fields(`gmail.com googlemail.com gmx.de gmx.net gmx.at gmx.ch gmx.com web.de t-online.de magenta.de freenet.de outlook.com outlook.de hotmail.com hotmail.de hotmail.fr live.com live.de msn.com
		yahoo.com yahoo.de yahoo.fr yahoo.it ymail.com icloud.com me.com mac.com aol.com aol.de mail.de mail.com mailbox.org posteo.de posteo.net proton.me protonmail.com pm.me tutanota.com tutanota.de tuta.com tuta.io
		arcor.de online.de vodafone.de kabelmail.de unitymedia.de o2online.de 1und1.de email.de bluewin.ch hispeed.ch sunrise.ch a1.net aon.at chello.at orange.fr free.fr laposte.net wanadoo.fr sfr.fr
		libero.it tiscali.it virgilio.it ziggo.nl kpnmail.nl hetnet.nl wp.pl o2.pl onet.pl interia.pl seznam.cz fastmail.com zoho.com hey.com yandex.ru mail.ru qq.com 163.com`) {
		providers[d] = true
	}
}

// Shared says whether a domain is a mail provider's: an address there says nothing about a company.
func Shared(domain string) bool { return providers[strings.ToLower(domain)] }
