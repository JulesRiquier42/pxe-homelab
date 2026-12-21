# PXE Homelab · Ligne de service

**Priorité** — Identifier l’installation à surveiller et lire sa dernière erreur. Sur le client, savoir à chaque étape quelle machine et quel disque seront concernés.

## Audit de départ

Revue de la version 1e05d9e. Le détecteur web relève quatre occurrences (dont la même famille déclarée deux fois dans le rapport) et deux remarques sur le quadrillage. La police seule ne constitue pas un défaut d’accessibilité. Les problèmes les plus importants concernent les états et la hiérarchie.

| Dimension | Web / 4 | GTK / 4 | Observation |
| --- | ---: | ---: | --- |
| Accessibilité | 2 | 2 | Raccourcis utiles, raccourcis à un caractère sans désactivation. Libellés GTK visuels sans association explicite aux champs. |
| Performance | 3 | 3 | Peu de dépendances. Le journal web reconstruit jusqu’à 500 lignes à chaque événement. Le catalogue GTK reconstruit sa grille à la saisie. |
| Thèmes | 2 | 1 | Couleurs locales et halos sur le web. Un seul thème GTK. |
| Adaptation | 2 | 2 | État du service masqué sous 900 px. Barre d’étapes et formulaire GTK rigides pour les petits écrans. |
| Cohérence | 2 | 2 | Sur le web, badge de disponibilité et OS statiques. Sur le client, erreurs mêlées au flux ordinaire. |
| Total indicatif | 11 | 10 | Audit du code et du parcours, sans certification de conformité. |

**P1** — Remplacer le statut constant par celui du flux. Faire remonter les échecs devant le catalogue. Rendre les erreurs GTK lisibles près de l’action. Donner un nom accessible aux champs et permettre de désactiver les touches simples.

**P2** — Distinguer chargement, catalogue vide et recherche infructueuse. Aligner les versions, limiter les reconstructions pendant la saisie et adapter les grilles aux écrans étroits.

**P3** — Enlever la bannière décorative et les halos. Remplacer les initiales génériques par une marque commune et des icônes de fonction.

## Direction

Le rythme vient des tableaux de départs. Les heures et identifiants sont alignés. Un même repère associe forme, couleur et libellé à chaque état. Le rouge signale un échec ou une destruction, jamais une simple absence. Les alertes des sources restent distinctes des erreurs d’installation.

Sur ordinateur, une colonne de navigation permanente encadre une seule surface de travail. À l’ouverture, les opérations et les incidents précèdent le journal puis l’accès au catalogue. Une machine en échec reste au premier plan. Les nombres sont calculés localement à partir des réponses du serveur. Aucun pourcentage estimé. Sur tablette la navigation se compacte. Sur mobile les lignes se replient avec les actions accessibles au pouce.

Le client GTK conserve ses contrôles natifs. Le trait bleu et le texte en gras indiquent l’étape active. Le journal reste visible sous le contenu défilant. Le récapitulatif reprend la cible et la confirmation de destruction exige toujours le chemin complet. Le thème est local à la session de démarrage.

## Couleurs

| Rôle | Sombre | Clair |
| --- | --- | --- |
| Fond | #101214 | #FFFFFF |
| Navigation et journal GTK | #16191D | #F6F7F9 |
| Contrôle | #1C2025 | #FFFFFF |
| Sélection | #213348 | #E3EDFC |
| Texte | #F0F3F6 | #171C23 |
| Texte secondaire | #ABB4BF | #505C6B |
| Accent et focus | #B9DAFF | #174C9B |
| Succès | #75D6AD | #146648 |
| Attention | #F3C681 | #815006 |
| Erreur | #FF9993 | #AC2A32 |

## Système

- Police sans empattement du système pour l’interface, DejaVu Sans sur Alpine. Chiffres tabulaires. Chasse fixe pour adresses, codes et horodatages. Titres 23 à 32 px, sections 16 à 20, corps 14 à 16, métadonnées 13. Les tailles web suivent les préférences du navigateur.
- Espacements sur une base de 4 px. Groupes de 8 à 12, sections de 24 à 32. Filets de séparation, rayons de 6 à 10. Boutons tactiles de 44 px de haut sur le web. Focus contrasté, lisible sans couleur.
- Boutons primaires bleu glacier en sombre, encre bleue en clair. Actions de consultation discrètes. Erreur près de son champ. Dialogues réservés aux saisies et décisions qui demandent un focus protégé.
- Transitions de 150 à 180 ms, sans mouvement imposé. L’état reste exprimé en texte. FR et EN conservent les mêmes parcours et raccourcis.
- Ne pas déclarer une installation réussie à partir du seul dernier événement de l’installeur. Les alertes du journal sont un historique, pas un nombre d’incidents ouverts.

## Contrôle

Vérifier connexion, accueil, images, installations, journal, paramètres, dialogues, clavier et retour de focus dans les deux thèmes. Sur GTK, vérifier accès, catalogue, versions, configuration, préparation, reprise et confirmation, sans lancer d’écriture sur disque. Relire les cas vides, déconnectés et les textes longs. Les cibles sont 320 à 1440 px sur le web et 800 × 600 à 1920 × 1080 pour les clients.

## Composants et adaptation

- La barre latérale web se resserre sous 1181 px. À 990 px, les cinq destinations passent en bas. À 760 px, les lignes se répartissent sur plusieurs niveaux. Les installations actives ou en échec passent avant les avertissements de sources. Les compteurs de cache et de versions restent secondaires.
- Les composants `heading`, `button`, `modal`, `jobList`, `logRow` et `releaseRow` partagent les mêmes variables CSS et les mêmes libellés bilingues. Les préférences du navigateur restent locales. Les touches simples peuvent être désactivées depuis l’aide.
- La navigation GTK garde quatre étapes et un journal fixe. La grille passe à une colonne sous 900 px. Un formulaire compact s’active sous 1020 px de large ou 720 px de haut. F4 change de thème sans réinitialiser la saisie.
- Un code de préparation ne vaut jamais confirmation finale du disque dans le parcours graphique. Modifier la configuration conserve les champs ordinaires et impose de renouveler mot de passe et accord de téléchargement.

## Retours des deux revues

La revue ergonomique a conduit à dissocier échec et niveau du journal, à préciser les contraintes Proxmox et à conserver un accès au retour avant l’envoi. La revue technique a conduit à protéger les dialogues contre les réponses tardives, à insérer les événements au fil de l’eau et à rétablir le focus du clavier après connexion.

Les captures GTK de contrôle ont couvert 800 × 600, 1024 × 768, 1280 × 800 et 1920 × 1080 hors écran. Le test du formulaire utilise un inventaire isolé. La vérification visuelle dans Chromium reste à réaliser avec le parcours de `tests/web_smoke.cjs`. Les contrôles statiques et les tests automatisés ne suffisent pas à établir la conformité WCAG 2.2 AA.
