export namespace config {
	
	export class Profile {
	    name: string;
	    namespace: string;
	    // Go type: time
	    lastUsed: any;
	    secretInFile: boolean;
	    secret?: string;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.namespace = source["namespace"];
	        this.lastUsed = this.convertValues(source["lastUsed"], null);
	        this.secretInFile = source["secretInFile"];
	        this.secret = source["secret"];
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

export namespace main {
	
	export class ConnectionInfo {
	    connected: boolean;
	    namespace: string;
	    keyringAvailable: boolean;
	    keyringReason: string;
	    profilePath: string;
	    templatePath: string;
	    storeError: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.namespace = source["namespace"];
	        this.keyringAvailable = source["keyringAvailable"];
	        this.keyringReason = source["keyringReason"];
	        this.profilePath = source["profilePath"];
	        this.templatePath = source["templatePath"];
	        this.storeError = source["storeError"];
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
	    kind: string;
	    topic: string;
	    name: string;
	    deadLetter: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EntityRef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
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
	
	export class Subscription {
	    name: string;
	    topic: string;
	    status: string;
	    counts: Counts;
	    sessionsEnabled: boolean;
	    lockDuration: string;
	    defaultTtl: string;
	    maxDeliveryCount: number;
	    forwardTo: string;
	    deadLetterOnExpiry: boolean;
	    deadLetterOnFilterError: boolean;
	    ruleCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Subscription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.topic = source["topic"];
	        this.status = source["status"];
	        this.counts = this.convertValues(source["counts"], Counts);
	        this.sessionsEnabled = source["sessionsEnabled"];
	        this.lockDuration = source["lockDuration"];
	        this.defaultTtl = source["defaultTtl"];
	        this.maxDeliveryCount = source["maxDeliveryCount"];
	        this.forwardTo = source["forwardTo"];
	        this.deadLetterOnExpiry = source["deadLetterOnExpiry"];
	        this.deadLetterOnFilterError = source["deadLetterOnFilterError"];
	        this.ruleCount = source["ruleCount"];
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
	export class Topic {
	    name: string;
	    status: string;
	    sizeBytes: number;
	    maxSizeMb: number;
	    partitioned: boolean;
	    defaultTtl: string;
	    subscriptions: Subscription[];
	    scheduledCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Topic(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.status = source["status"];
	        this.sizeBytes = source["sizeBytes"];
	        this.maxSizeMb = source["maxSizeMb"];
	        this.partitioned = source["partitioned"];
	        this.defaultTtl = source["defaultTtl"];
	        this.subscriptions = this.convertValues(source["subscriptions"], Subscription);
	        this.scheduledCount = source["scheduledCount"];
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
	export class Queue {
	    name: string;
	    status: string;
	    counts: Counts;
	    sizeBytes: number;
	    maxSizeMb: number;
	    sessionsEnabled: boolean;
	    partitioned: boolean;
	    lockDuration: string;
	    defaultTtl: string;
	    maxDeliveryCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Queue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.status = source["status"];
	        this.counts = this.convertValues(source["counts"], Counts);
	        this.sizeBytes = source["sizeBytes"];
	        this.maxSizeMb = source["maxSizeMb"];
	        this.sessionsEnabled = source["sessionsEnabled"];
	        this.partitioned = source["partitioned"];
	        this.lockDuration = source["lockDuration"];
	        this.defaultTtl = source["defaultTtl"];
	        this.maxDeliveryCount = source["maxDeliveryCount"];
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
	export class Namespace {
	    name: string;
	    queues: Queue[];
	    topics: Topic[];
	    sku: string;
	    // Go type: time
	    retrievedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Namespace(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.queues = this.convertValues(source["queues"], Queue);
	        this.topics = this.convertValues(source["topics"], Topic);
	        this.sku = source["sku"];
	        this.retrievedAt = this.convertValues(source["retrievedAt"], null);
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

