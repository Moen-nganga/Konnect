package ui

const supportEmail = "YOUR_EMAIL_HERE"

type section struct {
	Heading string
	Body    string
}

type document struct {
	Title    string
	Updated  string
	Sections []section
}

var privacyDocument = document{
	Title:   "Privacy Policy",
	Updated: "Last updated: December 2026",
	Sections: []section{
		{
			Heading: "1. Overview",
			Body:    "Konnect lets you view and control your own Windows PC from this phone. The app contains no advertising and no analytics, and it does not sell your data. This policy explains what is stored and what travels over the network when you use it.",
		},
		{
			Heading: "2. What is stored on your phone",
			Body:    "The app saves the server address you enter, your PC name, and a sign-in token that the server gives your phone when you sign in. Your password is not saved on the phone. These are kept in the app's private storage and are used only to reconnect to your PC. Tap \"Forget this PC\" or uninstall the app to delete them.",
		},
		{
			Heading: "3. What the relay server stores",
			Body:    "The relay server that connects your phone and your PC keeps a small database of devices. For each device it stores a random identifier, a name (your PC name, or \"phone\"), a one-way hash of the device token, the date it was created, and whether it has been revoked. For each PC it also stores a salted one-way hash of the password you chose, never the password itself.",
		},
		{
			Heading: "4. Your screen and your input",
			Body:    "While you are connected, pictures of your PC screen travel to your phone, and your taps, scrolls and typed keys travel to your PC. They pass through the relay server and are not saved there. They are not end-to-end encrypted, so whoever operates the relay server could technically see this traffic. Only use a relay server that you run yourself or fully trust, and use an https address.",
		},
		{
			Heading: "5. Permissions",
			Body:    "The app asks only for internet access. It does not use your camera, microphone, contacts, location or files.",
		},
		{
			Heading: "6. Sharing",
			Body:    "We do not share your information with anyone. If your relay server is hosted by a cloud provider, that provider handles network traffic and keeps its own logs under its own policy.",
		},
		{
			Heading: "7. Security",
			Body:    "Sign-in tokens are signed and expire, sign-in attempts are rate limited, and passwords are stored only as salted hashes. No system can be made perfectly secure, so choose a strong password and keep your server secrets private.",
		},
		{
			Heading: "8. Your choices",
			Body:    "You can forget your PC in the app at any time, uninstall the app, or ask the operator of your relay server to delete the stored device records.",
		},
		{
			Heading: "9. Children",
			Body:    "Konnect is not directed at children under 13, and we do not knowingly collect information from them.",
		},
		{
			Heading: "10. Changes",
			Body:    "We may update this policy. The latest version is always available from the menu in the app, with its date at the top.",
		},
		{
			Heading: "11. Contact",
			Body:    "Questions about privacy can be sent to " + supportEmail + ".",
		},
	},
}

var termsDocument = document{
	Title:   "Terms of Use",
	Updated: "Last updated: December 2026",
	Sections: []section{
		{
			Heading: "1. Acceptance",
			Body:    "By using Konnect you agree to these terms. If you do not agree, please do not use the app.",
		},
		{
			Heading: "2. What the app does",
			Body:    "Konnect shows the screen of your Windows PC on your phone and sends your touches and typing to that PC through a relay server.",
		},
		{
			Heading: "3. Your responsibilities",
			Body:    "Only connect to computers that you own or have clear permission to control. Keep your password, tokens and server secrets private. You are responsible for everything done through your paired devices.",
		},
		{
			Heading: "4. Acceptable use",
			Body:    "Do not use Konnect to access any computer without permission, to break the law, to harm others, or to interfere with, overload or attack a relay server or any network.",
		},
		{
			Heading: "5. Your relay server",
			Body:    "The app connects to the server address you enter. The person who runs that server is responsible for it, including its security, its availability and what it logs.",
		},
		{
			Heading: "6. Availability and changes",
			Body:    "The app may change, stop working or be withdrawn at any time. Connections depend on your network and your server, and we cannot promise that they will always be available or fast.",
		},
		{
			Heading: "7. No warranty",
			Body:    "Konnect is provided \"as is\" and \"as available\", without warranties of any kind, whether express or implied, including fitness for a particular purpose.",
		},
		{
			Heading: "8. Limitation of liability",
			Body:    "To the fullest extent allowed by law, the developer is not liable for any loss, damage or data loss that results from using the app, including actions taken on your PC through it.",
		},
		{
			Heading: "9. Ending your use",
			Body:    "You may stop using the app at any time by uninstalling it. Access may be ended if these terms are broken.",
		},
		{
			Heading: "10. Changes to these terms",
			Body:    "We may update these terms. Continuing to use the app after an update means you accept the new terms.",
		},
		{
			Heading: "11. Contact",
			Body:    "Questions about these terms can be sent to " + supportEmail + ".",
		},
	},
}