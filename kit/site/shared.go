package site

import (
	"strings"

	"golang.org/x/net/publicsuffix"
)

var providers = map[string]bool{}

// families are providers with a domain in many countries: yahoo.co.uk, outlook.at.
var families = map[string]bool{"gmail": true, "googlemail": true, "gmx": true, "hotmail": true, "outlook": true, "live": true, "msn": true, "yahoo": true, "ymail": true, "aol": true, "icloud": true, "tutanota": true, "protonmail": true}

func init() {
	for _, d := range strings.Fields(`gmail.com googlemail.com gmx.de gmx.net gmx.at gmx.ch gmx.com web.de t-online.de magenta.de freenet.de outlook.com outlook.de hotmail.com hotmail.de hotmail.fr live.com live.de msn.com
		yahoo.com yahoo.de yahoo.fr yahoo.it ymail.com icloud.com me.com mac.com aol.com aol.de mail.de mail.com mailbox.org posteo.de posteo.net proton.me protonmail.com pm.me tutanota.com tutanota.de tuta.com tuta.io
		arcor.de online.de vodafone.de kabelmail.de unitymedia.de o2online.de 1und1.de email.de bluewin.ch hispeed.ch sunrise.ch a1.net aon.at chello.at orange.fr free.fr laposte.net wanadoo.fr sfr.fr
		libero.it tiscali.it virgilio.it ziggo.nl kpnmail.nl hetnet.nl wp.pl o2.pl onet.pl interia.pl seznam.cz fastmail.com zoho.com hey.com yandex.ru mail.ru qq.com 163.com
		netcologne.de kabelbw.de ewetel.net ewe.net alice.de alice-dsl.net alice-dsl.de osnanet.de htp-tel.de t-mobile.de versanet.de tele2.de gmx.eu gmx.info gmx.org gmx.biz
		upcmail.net inode.at liwest.at utanet.at sbg.at vol.at quickline.ch btinternet.com skynet.be telenet.be comcast.net verizon.net att.net rocketmail.com runbox.com startmail.com disroot.org riseup.net`) {
		providers[d] = true
	}
}

// Shared says whether a domain is a mail provider's: an address there says nothing about a company.
func Shared(domain string) bool {
	domain = strings.ToLower(domain)
	if providers[domain] {
		return true
	}
	first, _, _ := strings.Cut(domain, ".")
	if !families[first] {
		return false
	}
	own, err := publicsuffix.EffectiveTLDPlusOne(domain)
	return err == nil && own == domain
}
