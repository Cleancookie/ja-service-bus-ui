export namespace audit {
	
	export class Page {
	    messages: sb.Message[];
	    cursor: string;
	    exhausted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Page(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.messages = this.convertValues(source["messages"], sb.Message);
	        this.cursor = source["cursor"];
	        this.exhausted = source["exhausted"];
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

}

export namespace azure {
	
	export class AuthInfo {
	    signedIn: boolean;
	    account: string;
	    tenantId: string;
	    logPath: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.signedIn = source["signedIn"];
	        this.account = source["account"];
	        this.tenantId = source["tenantId"];
	        this.logPath = source["logPath"];
	    }
	}
	export class EntityNode {
	    name: string;
	    kind: string;
	    topic: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new EntityNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.topic = source["topic"];
	        this.status = source["status"];
	    }
	}
	export class Entities {
	    queues: EntityNode[];
	    topics: EntityNode[];
	
	    static createFrom(source: any = {}) {
	        return new Entities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.queues = this.convertValues(source["queues"], EntityNode);
	        this.topics = this.convertValues(source["topics"], EntityNode);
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
	
	export class NamespaceInfo {
	    id: string;
	    name: string;
	    fqdn: string;
	    resourceGroup: string;
	    location: string;
	    sku: string;
	
	    static createFrom(source: any = {}) {
	        return new NamespaceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.fqdn = source["fqdn"];
	        this.resourceGroup = source["resourceGroup"];
	        this.location = source["location"];
	        this.sku = source["sku"];
	    }
	}
	export class PropsSection {
	    title: string;
	    resource: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new PropsSection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.title = source["title"];
	        this.resource = source["resource"];
	    }
	}
	export class PropsTarget {
	    nsId: string;
	    kind: string;
	    topic: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new PropsTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nsId = source["nsId"];
	        this.kind = source["kind"];
	        this.topic = source["topic"];
	        this.name = source["name"];
	    }
	}
	export class Subscription {
	    id: string;
	    name: string;
	    tenantId: string;
	
	    static createFrom(source: any = {}) {
	        return new Subscription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.tenantId = source["tenantId"];
	    }
	}

}

export namespace config {
	
	export class Settings {
	    theme: string;
	    fontSizePx: number;
	    animationScale?: number;
	    hotkeys: Record<string, Array<string>>;
	    sidebarWidthPx: number;
	    detailWidthPx: number;
	    sidebarHidden: boolean;
	    detailHidden: boolean;
	    auditCosmosEndpoint: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.fontSizePx = source["fontSizePx"];
	        this.animationScale = source["animationScale"];
	        this.hotkeys = source["hotkeys"];
	        this.sidebarWidthPx = source["sidebarWidthPx"];
	        this.detailWidthPx = source["detailWidthPx"];
	        this.sidebarHidden = source["sidebarHidden"];
	        this.detailHidden = source["detailHidden"];
	        this.auditCosmosEndpoint = source["auditCosmosEndpoint"];
	    }
	}
	export class Template {
	    name: string;
	    description: string;
	    entity: string;
	    body: string;
	    contentType: string;
	    subject: string;
	    applicationProperties: Record<string, any>;
	    builtIn: boolean;
	    // Go type: time
	    lastUsed: any;
	
	    static createFrom(source: any = {}) {
	        return new Template(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.entity = source["entity"];
	        this.body = source["body"];
	        this.contentType = source["contentType"];
	        this.subject = source["subject"];
	        this.applicationProperties = source["applicationProperties"];
	        this.builtIn = source["builtIn"];
	        this.lastUsed = this.convertValues(source["lastUsed"], null);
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

}

export namespace sb {
	
	export class Counts {
	    active: number;
	    deadLetter: number;
	    scheduled: number;
	    transferred: number;
	    transferDeadLetter: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new Counts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.deadLetter = source["deadLetter"];
	        this.scheduled = source["scheduled"];
	        this.transferred = source["transferred"];
	        this.transferDeadLetter = source["transferDeadLetter"];
	        this.total = source["total"];
	    }
	}
	export class EntityRef {
	    namespace: string;
	    kind: string;
	    topic: string;
	    name: string;
	    deadLetter: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EntityRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.namespace = source["namespace"];
	        this.kind = source["kind"];
	        this.topic = source["topic"];
	        this.name = source["name"];
	        this.deadLetter = source["deadLetter"];
	    }
	}
	export class Message {
	    sequenceNumber: number;
	    messageId: string;
	    correlationId: string;
	    subject: string;
	    contentType: string;
	    sessionId: string;
	    partitionKey: string;
	    replyTo: string;
	    replyToSessionId: string;
	    to: string;
	    deliveryCount: number;
	    // Go type: time
	    enqueuedTime?: any;
	    // Go type: time
	    expiresAt?: any;
	    // Go type: time
	    scheduledEnqueueTime?: any;
	    // Go type: time
	    lockedUntil?: any;
	    timeToLive: string;
	    state: string;
	    applicationProperties: Record<string, any>;
	    deadLetterReason: string;
	    deadLetterDescription: string;
	    deadLetterSource: string;
	    body: string;
	    bodyBase64: string;
	    bodyKind: string;
	    bodySize: number;
	    locked: boolean;
	    lockToken: string;
	    auditId?: string;
	    raw: string;
	    unparsed?: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new Message(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sequenceNumber = source["sequenceNumber"];
	        this.messageId = source["messageId"];
	        this.correlationId = source["correlationId"];
	        this.subject = source["subject"];
	        this.contentType = source["contentType"];
	        this.sessionId = source["sessionId"];
	        this.partitionKey = source["partitionKey"];
	        this.replyTo = source["replyTo"];
	        this.replyToSessionId = source["replyToSessionId"];
	        this.to = source["to"];
	        this.deliveryCount = source["deliveryCount"];
	        this.enqueuedTime = this.convertValues(source["enqueuedTime"], null);
	        this.expiresAt = this.convertValues(source["expiresAt"], null);
	        this.scheduledEnqueueTime = this.convertValues(source["scheduledEnqueueTime"], null);
	        this.lockedUntil = this.convertValues(source["lockedUntil"], null);
	        this.timeToLive = source["timeToLive"];
	        this.state = source["state"];
	        this.applicationProperties = source["applicationProperties"];
	        this.deadLetterReason = source["deadLetterReason"];
	        this.deadLetterDescription = source["deadLetterDescription"];
	        this.deadLetterSource = source["deadLetterSource"];
	        this.body = source["body"];
	        this.bodyBase64 = source["bodyBase64"];
	        this.bodyKind = source["bodyKind"];
	        this.bodySize = source["bodySize"];
	        this.locked = source["locked"];
	        this.lockToken = source["lockToken"];
	        this.auditId = source["auditId"];
	        this.raw = source["raw"];
	        this.unparsed = source["unparsed"];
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
	export class LockedBatch {
	    messages: Message[];
	    lockSessionId: string;
	
	    static createFrom(source: any = {}) {
	        return new LockedBatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.messages = this.convertValues(source["messages"], Message);
	        this.lockSessionId = source["lockSessionId"];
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
	
	export class OpResult {
	    succeeded: number[];
	    failed: Record<string, string>;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new OpResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.succeeded = source["succeeded"];
	        this.failed = source["failed"];
	        this.message = source["message"];
	    }
	}
	export class PeekPage {
	    messages: Message[];
	    nextSequence: number;
	    exhausted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PeekPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.messages = this.convertValues(source["messages"], Message);
	        this.nextSequence = source["nextSequence"];
	        this.exhausted = source["exhausted"];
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
	export class PurgeResult {
	    deleted: number;
	    elapsed: string;
	    truncated: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new PurgeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.deleted = source["deleted"];
	        this.elapsed = source["elapsed"];
	        this.truncated = source["truncated"];
	        this.message = source["message"];
	    }
	}
	export class ResubmitOptions {
	    targetEntity: string;
	    removeOriginal: boolean;
	    scanLimit: number;
	
	    static createFrom(source: any = {}) {
	        return new ResubmitOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetEntity = source["targetEntity"];
	        this.removeOriginal = source["removeOriginal"];
	        this.scanLimit = source["scanLimit"];
	    }
	}
	export class Rule {
	    name: string;
	    filterType: string;
	    sqlExpression: string;
	    correlationId: string;
	    correlationProperties: Record<string, string>;
	    action: string;
	
	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.filterType = source["filterType"];
	        this.sqlExpression = source["sqlExpression"];
	        this.correlationId = source["correlationId"];
	        this.correlationProperties = source["correlationProperties"];
	        this.action = source["action"];
	    }
	}
	export class ScanReport {
	    scanned: number;
	    abandoned: number;
	    targetsFound: number;
	    targetsRequested: number;
	    hitScanLimit: boolean;
	    elapsedMs: number;
	
	    static createFrom(source: any = {}) {
	        return new ScanReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scanned = source["scanned"];
	        this.abandoned = source["abandoned"];
	        this.targetsFound = source["targetsFound"];
	        this.targetsRequested = source["targetsRequested"];
	        this.hitScanLimit = source["hitScanLimit"];
	        this.elapsedMs = source["elapsedMs"];
	    }
	}
	export class SendOptions {
	    namespace: string;
	    entity: string;
	    body: string;
	    contentType: string;
	    subject: string;
	    messageId: string;
	    correlationId: string;
	    sessionId: string;
	    partitionKey: string;
	    applicationProperties: Record<string, any>;
	    scheduleFor: string;
	
	    static createFrom(source: any = {}) {
	        return new SendOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.namespace = source["namespace"];
	        this.entity = source["entity"];
	        this.body = source["body"];
	        this.contentType = source["contentType"];
	        this.subject = source["subject"];
	        this.messageId = source["messageId"];
	        this.correlationId = source["correlationId"];
	        this.sessionId = source["sessionId"];
	        this.partitionKey = source["partitionKey"];
	        this.applicationProperties = source["applicationProperties"];
	        this.scheduleFor = source["scheduleFor"];
	    }
	}
	export class TargetedResult {
	    succeeded: number[];
	    failed: Record<string, string>;
	    message: string;
	    scan: ScanReport;
	
	    static createFrom(source: any = {}) {
	        return new TargetedResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.succeeded = source["succeeded"];
	        this.failed = source["failed"];
	        this.message = source["message"];
	        this.scan = this.convertValues(source["scan"], ScanReport);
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

}

export namespace selfupdate {
	
	export class Release {
	    current: string;
	    latest: string;
	    newer: boolean;
	    notes: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new Release(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.newer = source["newer"];
	        this.notes = source["notes"];
	        this.url = source["url"];
	    }
	}

}

