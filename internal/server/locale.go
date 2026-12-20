package server

import "strings"

// Keep the existing API messages for older clients. Send both languages so
// switching languages never requires resubmitting a form or reopening SSE.
var englishErrors = map[string]string{
	"Requête invalide":          "Invalid request",
	"En-tête de requête requis": "Required request header missing",
	"Trop de tentatives":        "Too many attempts. Try again later.",
	"Identifiants invalides":    "Invalid credentials",
	"Connexion requise":         "Sign-in required",
	"Mot de passe actuel invalide ou nouveau mot de passe trop court": "Check the current password and use a new password of 12 to 256 characters.",
	"Écriture impossible": "Unable to write the file",
	"Version inconnue":    "Unknown release",
	"version inconnue":    "Unknown release",
	"La version a changé, actualise le catalogue et confirme à nouveau":      "The release changed. Refresh the catalog and confirm again.",
	"Cette image doit être importée":                                         "This image must be imported",
	"Route inconnue":                                                         "Unknown route",
	"Flux indisponible":                                                      "Event stream unavailable",
	"Métadonnées invalides":                                                  "Invalid metadata",
	"Arch officiel est disponible en amd64":                                  "Official Arch images require amd64",
	"Stockage indisponible":                                                  "Storage unavailable",
	"Import interrompu ou trop volumineux":                                   "Import interrupted or file too large",
	"Lecture impossible":                                                     "Unable to read the file",
	"Image ISO 9660 invalide":                                                "Invalid ISO 9660 image",
	"Version majeure Rocky requise":                                          "Rocky major version required",
	"préparation précédente échouée":                                         "Previous preparation failed",
	"image indisponible, téléchargement explicite requis":                    "Image unavailable. Explicit download required.",
	"source ou somme absente":                                                "Missing source or checksum",
	"la version a changé, confirme à nouveau le téléchargement":              "The release changed. Confirm the download again.",
	"image absente du cache, télécharge-la ou importe-la avant de continuer": "Download or import the missing image before continuing.",
	"hostname ou domaine invalide":                                           "Invalid hostname or domain",
	"nom d’utilisateur invalide":                                             "Invalid username",
	"disque invalide, exemple /dev/nvme0n1":                                  "Invalid target disk. Use a device path such as /dev/nvme0n1.",
	"confirmation ERASE requise":                                             "Type ERASE to confirm",
	"mot de passe de 12 à 256 caractères requis":                             "Use a password of 12 to 256 characters",
	"adresse MAC invalide":                                                   "Invalid MAC address",
	"MAC réseau requis pour Ubuntu avec IP statique":                         "Ubuntu requires a MAC address for static IPv4",
	"CIDR IPv4 invalide":                                                     "Invalid IPv4 address or prefix",
	"passerelle et DNS IPv4 requis":                                          "IPv4 gateway and DNS server required",
	"CIDR requis pour le réseau statique":                                    "IPv4 address and prefix required for static networking",
	"Proxmox exige une IP statique et un e-mail valide":                      "Proxmox requires a static IP and a valid email address",
	"hachage du mot de passe impossible, vérifier openssl":                   "Unable to hash the password. Check OpenSSL.",
	"hachage invalide":                                                       "Invalid password hash",
	"distribution inconnue":                                                  "Unknown distribution",
	"ISO Proxmox préparée introuvable":                                       "Prepared Proxmox ISO not found",
	"UUID de volume Proxmox introuvable":                                     "Proxmox volume UUID not found",
	"compression initrd inconnue":                                            "Unknown initrd compression",
	"SHA256 incorrect":                                                       "SHA-256 mismatch",
	"Progression invalide":                                                   "Invalid progress",
	"Installation inconnue":                                                  "Unknown installation",
	"Installation indisponible":                                              "Installation unavailable",
	"Code invalide, expiré ou incompatible":                                  "Invalid, expired or incompatible code",
	"Image Pi incompatible":                                                  "Incompatible Pi image",
	"Image incompatible":                                                     "Incompatible image",
	"dossier de données déjà utilisé par une autre instance":                 "Data directory already used by another instance",
	"espace disque insuffisant":                                              "Not enough disk space",
	"image utilisée par une installation en cours":                           "This image is used by an active installation",
}

var errorDetails = strings.NewReplacer(
	"lecture ISO impossible avec bsdtar:", "Unable to read ISO with bsdtar:",
	"fichier de démarrage absent de l’ISO :", "Boot file missing from ISO:",
	"préparation Proxmox échouée", "Proxmox preparation failed",
	"vérifier l’assistant, xorriso et l’espace disque", "check the assistant, xorriso and free space",
	" a échoué :", " failed:",
	"suppression impossible :", "Unable to delete:",
	"espace disque insuffisant", "not enough disk space",
)

func englishError(msg string) string {
	if en, ok := englishErrors[msg]; ok {
		return en
	}
	// Preserve details from external tools.
	return errorDetails.Replace(msg)
}

func englishName(r Release) string {
	if r.OS == "ubuntu-pi" {
		return "Ubuntu Server for Pi"
	}
	return r.Name
}
