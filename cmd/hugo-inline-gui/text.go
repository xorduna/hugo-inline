package main

// texts holds the window's texts in each language.
var texts = map[string]map[string]string{
	"en": {
		"site": "Site", "choose": "Choose…", "chooseTitle": "Choose the Hugo site folder",
		"lang": "Language", "panel": "Panel", "advanced": "Advanced options",
		"addr": "Address", "hugoPort": "Hugo port", "hugoBin": "Hugo binary",
		"publicURL": "Public URL", "imagesDir": "Images folder", "maxUpload": "Max upload (MB)",
		"start": "Start", "stop": "Stop", "open": "Open in browser",
		"stopped": "Stopped", "starting": "Starting…", "running": "Running",
		"failed": "Stopped with an error (see the logs)",
		"all":    "All", "clear": "Clear",
		"helpTitle": "How it works",
		"help": `1. Choose your Hugo site folder.
2. Press **Start**: hugo starts with the editor.
3. Press **Open in browser** and edit the pages in place. Changes are saved to the site's files.`,
		"helpOptions": `**Advanced options**

- **Address**: where the editor opens.
- **Hugo port**: hugo's internal port.
- **Hugo binary**: the hugo program, if it is not in the usual place.
- **Public URL**: only if you reach it from another address.
- **Images folder**: where uploaded images are saved, inside the site.
- **Max upload**: the largest image you can upload.
- **Panel**: overlay floats over the page, push moves the page aside.`,
	},
	"ca": {
		"site": "Site", "choose": "Tria…", "chooseTitle": "Tria la carpeta del site de Hugo",
		"lang": "Idioma", "panel": "Panell", "advanced": "Opcions avançades",
		"addr": "Adreça", "hugoPort": "Port hugo", "hugoBin": "Binari hugo",
		"publicURL": "URL pública", "imagesDir": "Carpeta imatges", "maxUpload": "Mida màx. (MB)",
		"start": "Engega", "stop": "Atura", "open": "Obre al navegador",
		"stopped": "Aturat", "starting": "Engegant…", "running": "En marxa",
		"failed": "Aturat amb un error (mira els logs)",
		"all":    "Tots", "clear": "Neteja",
		"helpTitle": "Com funciona",
		"help": `1. Tria la carpeta del teu site de Hugo.
2. Prem **Engega**: s'engega hugo amb l'editor.
3. Prem **Obre al navegador** i edita les pàgines directament. Els canvis es desen als fitxers del site.`,
		"helpOptions": `**Opcions avançades**

- **Adreça**: on s'obre l'editor.
- **Port hugo**: el port intern de hugo.
- **Binari hugo**: el programa hugo, si no és al lloc habitual.
- **URL pública**: només si hi entres des d'una altra adreça.
- **Carpeta imatges**: on es desen les imatges que puges, dins del site.
- **Mida màx.**: la mida màxima d'una imatge.
- **Panell**: overlay flota sobre la pàgina, push l'empeny cap a un costat.`,
	},
}

// languages in the order the selector shows them.
var languages = []struct{ code, name string }{{"ca", "Català"}, {"en", "English"}}
