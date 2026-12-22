# SofaNotes

[Site de SofaNotes](https://laurentplagne.github.io/SofaNotes/fr/) · [Read in English](README.md)

**Review from the sofa.** Ouvrez un PDF, une page HTML ou du code sur votre téléphone en scannant un QR code. Sélectionnez un passage, dictez votre remarque et retrouvez-la sur votre ordinateur dans un export Markdown prêt à transmettre à un collègue ou à un agent.

![Un ordinateur affiche un QR code. Sur le canapé, une personne dicte une remarque sur un passage depuis son téléphone. Les commentaires structurés reviennent sur l’ordinateur.](docs/review-from-the-sofa.webp)

## Démarrage rapide

1. Dans les [releases GitHub](https://github.com/LaurentPlagne/SofaNotes/releases), téléchargez et décompressez l’archive de votre système. Pour un Mac Apple Silicon, choisissez `sofa-notes-darwin-arm64.tar.gz`. Le binaire s’exécute sans installer Go. Si aucune archive ne correspond à votre système, vous pouvez [compiler depuis les sources](#compiler-depuis-les-sources).
2. Depuis le dossier décompressé, lancez SofaNotes sur le document ou le dossier à relire.

   ```sh
   # macOS et Linux
   ./sofa-notes "$HOME/Documents/Mon rapport.pdf"
   ./sofa-notes "$HOME/chemin/vers/mon-projet"
   ```

   ```powershell
   # Windows (PowerShell)
   .\sofa-notes.exe "$HOME\Documents\Mon rapport.pdf"
   ```

3. Sur un téléphone ou une tablette connecté au même réseau, scannez le QR code affiché dans le terminal. Vous pouvez aussi saisir l’adresse affichée à côté.
4. Touchez **💬**, puis tapez votre remarque ou dictez-la avec le micro du clavier. Retrouvez-la dans **`Comments.md`**, à côté du fichier ou à la racine du dossier partagé.

Sur Mac, vous pouvez glisser un fichier du Finder dans le Terminal après avoir saisi `./sofa-notes `, puis appuyer sur Entrée. Arrêtez le partage avec **Ctrl+C**.

## Relire et annoter

| Contenu | Pour donner du contexte à la remarque |
| --- | --- |
| PDF | Touchez 💬 pour commenter la page ou sélectionnez d’abord un passage. La vue **Texte** adapte le texte à l’écran et la vue **PDF** conserve la mise en page. Les scans s’annotent par page. |
| Code et Markdown | Touchez un numéro de ligne, puis éventuellement un second pour sélectionner une plage. **A+** agrandit le texte et **retour ligne** replie les lignes longues. |
| HTML | Sélectionnez un passage avant de toucher 💬. Pour une page avec des images ou des feuilles de style locales, partagez le dossier qui les contient. |

Dans le panneau 💬, **Tous les commentaires** ouvre la page de relecture. Les liens PDF ramènent à la page et au passage surligné. En mode fichier, la page de relecture et **Tout effacer** s’appliquent au fichier ouvert.

`Comments.md` rassemble les remarques du dossier avec leur chemin, leurs lignes ou leur numéro de page, et l’extrait concerné. C’est le fichier à joindre à une demande de correction.

SofaNotes conserve les annotations modifiables dans `.commentaires.json`. Rouvrez un fichier ou un dossier annoté avec une version précédente pour régénérer `Comments.md` depuis ces données. Un fichier `COMMENTAIRES.md` existant reste disponible comme ancien export. Si un document nommé `Comments.md` existe déjà dans le dossier, SofaNotes utilise un nom numéroté libre, par exemple `Comments (2).md`, et affiche son chemin dans le terminal.

## Options et connexion

- Sans chemin, la commande partage le répertoire courant. Un dossier s’ouvre sur `index.html` s’il est présent, ou sur la liste des fichiers.
- Si le port 8000 est occupé, placez `-port 8080` avant le chemin, par exemple `./sofa-notes -port 8080 rapport.pdf`. `-noqr` masque le QR code et `-h` affiche l’aide.
- Si le téléphone ne se connecte pas, vérifiez que les appareils sont sur le même réseau et que le pare-feu de l’ordinateur autorise les connexions entrantes. Vous pouvez tester d’abord l’adresse `http://localhost:8000/` sur l’ordinateur qui héberge le partage.
- Si macOS bloque l’exécution du binaire téléchargé, vous pouvez le compiler sur votre Mac. Les archives contiennent des binaires sans notarisation Apple. [À propos de la vérification des apps sur Mac](https://support.apple.com/fr-fr/102445)
- Le serveur utilise HTTP sans compte. Toute personne pouvant joindre son adresse peut ouvrir le partage et modifier les remarques. Utilisez-le sur un réseau de confiance et partagez uniquement les fichiers à relire.

## Compiler depuis les sources

La compilation requiert Go 1.24.7 ou plus récent. Lancez les commandes depuis le dossier du projet.

```sh
go build -o sofa-notes .
go test ./...
./sofa-notes "/chemin/vers/rapport.pdf"
```

Sur Windows, utilisez `go build -o sofa-notes.exe .`. Go embarque l’interface et [PDF.js 6.5.438](https://github.com/mozilla/pdf.js/releases/tag/v6.5.438) dans le binaire. Les fichiers d’origine et les annotations sont servis depuis l’ordinateur hôte. PDF.js fonctionne sans Internet.

Le serveur et ses tests sont à la racine. [`web/`](web/) contient l’interface, le lecteur PDF et les ressources PDF.js avec leurs licences. Le [script de distribution](scripts/package.sh) assemble les binaires et les notices de tiers pour macOS, Linux et Windows.

Le [workflow GitHub](.github/workflows/build.yml) vérifie le projet sur les trois systèmes. Lorsqu’un tag versionné comme `v0.1.0` est poussé, il joint les cinq archives `sofa-notes-*` à un brouillon de release.

## Licence

Le code de SofaNotes est sous [licence MIT](LICENSE). PDF.js et ses ressources conservent leurs [licences de tiers](web/pdfjs/).
