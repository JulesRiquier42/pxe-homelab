# PXE Homelab

## Platform
Console web FR/EN sur ordinateur, tablette et téléphone. Client GTK 3 plein écran sur les machines de destination.

## Stack
Go embarque index.html, style.css, i18n.js et app.js. JavaScript natif, HTTP JSON, flux SSE, import XHR. Aucun service externe pour l’interface.

## Users
Administrateur du homelab qui prépare et surveille les installations sur son réseau de déploiement.

## Product Purpose
Voir en priorité les installations en cours et les erreurs. Préparer les supports et les codes puis suivre les événements remontés par le serveur.

## Positioning
Console réseau locale pour l’exploitation quotidienne, inspirée de la précision de Linear et Vercel.

## Operating Context
Session administrateur, ordinateur au clavier ou écran mobile près d’une machine. Les sources distantes peuvent être indisponibles.

## Capabilities and Constraints
Conserver les cinq rubriques, authentification, codes, filtres, import ISO, vérification des versions, téléchargement explicite, préparation, journal et préférences. Conserver les parcours textuels iPXE et Pi existants. Aucune modification du serveur ni des API.

## Brand Commitments
Sombre et clair soignés, hiérarchie sobre, sans décor superflu. Repères stables pour les statuts et les actions.

## Evidence on Hand
README, docs/architecture.md, internal/server, tests/interface.test.js, catalogue conservé par le projet. Priorité de surveillance confirmée par le propriétaire.

## Product Principles
Ne jamais simuler une mesure, un état de connexion ou la réussite du démarrage. Montrer les erreurs et la prochaine action possible. Préserver la saisie.

## Accessibility & Inclusion
Viser WCAG 2.2 AA, navigation complète au clavier, contraste, focus visible, mouvement réduit, zoom et textes bilingues.

## Client GTK
Le périmètre comprend aussi le parcours plein écran GTK 3 sur Alpine en mémoire, piloté au clavier. Il faut distinguer la consultation, le consentement au transfert, la préparation et la confirmation finale. Conserver les protections, les raccourcis et les contrôles du matériel. Le texte iPXE reste indépendant.
