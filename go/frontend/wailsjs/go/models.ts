export namespace main {

	export class EnvInfo {
	    ffmpeg: string;
	    ffprobe: string;
	    ok: boolean;

	    static createFrom(source: any = {}) {
	        return new EnvInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ffmpeg = source["ffmpeg"];
	        this.ffprobe = source["ffprobe"];
	        this.ok = source["ok"];
	    }
	}

}

export namespace updatecore {

	export class Item {
	    id: string;
	    label: string;
	    current: string;
	    latest: string;
	    path: string;
	    source: string;
	    manualOnly: boolean;
	    state: string;
	    message: string;
	    notes: string;
	    page: string;
	    size: number;
	    downloaded: number;

	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.path = source["path"];
	        this.source = source["source"];
	        this.manualOnly = source["manualOnly"];
	        this.state = source["state"];
	        this.message = source["message"];
	        this.notes = source["notes"];
	        this.page = source["page"];
	        this.size = source["size"];
	        this.downloaded = source["downloaded"];
	    }
	}
	export class Local {
	    Path: string;
	    Source: string;
	    Version: string;
	    Revision: number;
	    Managed: boolean;

	    static createFrom(source: any = {}) {
	        return new Local(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Path = source["Path"];
	        this.Source = source["Source"];
	        this.Version = source["Version"];
	        this.Revision = source["Revision"];
	        this.Managed = source["Managed"];
	    }
	}
	export class Source {
	    mode: string;
	    mirror: string;

	    static createFrom(source: any = {}) {
	        return new Source(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.mirror = source["mirror"];
	    }
	}
	export class Snapshot {
	    items: Item[];
	    source: Source;
	    checked: string;
	    error: string;
	    busy: boolean;
	    result: string;

	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Item);
	        this.source = this.convertValues(source["source"], Source);
	        this.checked = source["checked"];
	        this.error = source["error"];
	        this.busy = source["busy"];
	        this.result = source["result"];
	    }

		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

	export class Tool {
	    name: string;
	    configured: string;
	    path: string;
	    error: string;

	    static createFrom(source: any = {}) {
	        return new Tool(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.configured = source["configured"];
	        this.path = source["path"];
	        this.error = source["error"];
	    }
	}
	export class UpdateInfo {
	    hasUpdate: boolean;
	    currentVersion: string;
	    latestVersion: string;
	    releaseName: string;
	    releaseNotes: string;
	    releaseUrl: string;
	    downloadUrl: string;
	    assetName: string;
	    assetSize: number;

	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasUpdate = source["hasUpdate"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseName = source["releaseName"];
	        this.releaseNotes = source["releaseNotes"];
	        this.releaseUrl = source["releaseUrl"];
	        this.downloadUrl = source["downloadUrl"];
	        this.assetName = source["assetName"];
	        this.assetSize = source["assetSize"];
	    }
	}

}

export namespace video {

	export class MediaInfo {
	    path: string;
	    name: string;
	    ext: string;
	    duration: number;
	    width: number;
	    height: number;
	    fps: number;
	    format: string;
	    videoCodec: string;
	    audioCodecs: string[];
	    audioCount: number;
	    subtitleCount: number;
	    subtitleCodecs: string[];
	    chapterCount: number;
	    rotation: number;
	    sizeBytes: number;
	    needsProxy: boolean;

	    static createFrom(source: any = {}) {
	        return new MediaInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.ext = source["ext"];
	        this.duration = source["duration"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.fps = source["fps"];
	        this.format = source["format"];
	        this.videoCodec = source["videoCodec"];
	        this.audioCodecs = source["audioCodecs"];
	        this.audioCount = source["audioCount"];
	        this.subtitleCount = source["subtitleCount"];
	        this.subtitleCodecs = source["subtitleCodecs"];
	        this.chapterCount = source["chapterCount"];
	        this.rotation = source["rotation"];
	        this.sizeBytes = source["sizeBytes"];
	        this.needsProxy = source["needsProxy"];
	    }
	}

}

