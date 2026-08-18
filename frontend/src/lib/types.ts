// Hand-written mirrors of the Go DTOs. The generated models in wailsjs/go are
// classes with a runtime constructor; these are plain shapes, which is all the
// UI needs and keeps reactive state cheap to copy.

export type EntityKind = "queue" | "subscription";

export interface EntityRef {
  kind: EntityKind;
  topic: string;
  name: string;
  deadLetter: boolean;
}

export interface Counts {
  active: number;
  deadLetter: number;
  scheduled: number;
  transferred: number;
  transferDeadLetter: number;
  total: number;
}

export interface Queue {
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
}

export interface Subscription {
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
}

export interface Topic {
  name: string;
  status: string;
  sizeBytes: number;
  maxSizeMb: number;
  partitioned: boolean;
  defaultTtl: string;
  subscriptions: Subscription[] | null;
  scheduledCount: number;
}

export interface Namespace {
  name: string;
  queues: Queue[] | null;
  topics: Topic[] | null;
  sku: string;
  retrievedAt: string;
}

export interface Rule {
  name: string;
  filterType: string;
  sqlExpression: string;
  correlationId: string;
  correlationProperties: Record<string, string> | null;
  action: string;
}

export interface Message {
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
  enqueuedTime?: string;
  expiresAt?: string;
  scheduledEnqueueTime?: string;
  lockedUntil?: string;
  timeToLive: string;
  state: string;
  applicationProperties: Record<string, unknown> | null;
  deadLetterReason: string;
  deadLetterDescription: string;
  deadLetterSource: string;
  body: string;
  bodyBase64: string;
  bodyKind: "json" | "text" | "binary";
  bodySize: number;
  locked: boolean;
  lockToken: string;
}

export interface PeekPage {
  messages: Message[] | null;
  nextSequence: number;
  exhausted: boolean;
}

export interface LockedBatch {
  messages: Message[] | null;
  lockSessionId: string;
}

export interface OpResult {
  succeeded: number[] | null;
  failed: Record<string, string> | null;
  message: string;
}

export interface ScanReport {
  scanned: number;
  abandoned: number;
  targetsFound: number;
  targetsRequested: number;
  hitScanLimit: boolean;
  elapsedMs: number;
}

export interface TargetedResult extends OpResult {
  scan: ScanReport;
}

export interface PurgeResult {
  deleted: number;
  elapsed: string;
  truncated: boolean;
  message: string;
}

export interface ResubmitOptions {
  targetEntity: string;
  removeOriginal: boolean;
  scanLimit: number;
}

export interface SendOptions {
  entity: string;
  body: string;
  contentType: string;
  subject: string;
  messageId: string;
  correlationId: string;
  sessionId: string;
  partitionKey: string;
  applicationProperties: Record<string, unknown>;
  scheduleFor: string;
}

export interface ConnectionInfo {
  connected: boolean;
  namespace: string;
  keyringAvailable: boolean;
  keyringReason: string;
  profilePath: string;
  templatePath: string;
  storeError: string;
}

export interface Profile {
  name: string;
  namespace: string;
  lastUsed: string;
  secretInFile: boolean;
}

export interface Template {
  name: string;
  description: string;
  entity: string;
  body: string;
  contentType: string;
  subject: string;
  applicationProperties: Record<string, unknown> | null;
  builtIn: boolean;
  lastUsed: string;
}

/** entityKey matches the Go side's identity, including the dead-letter flag. */
export function entityKey(ref: EntityRef): string {
  return ref.kind === "queue"
    ? `q:${ref.name}:${ref.deadLetter}`
    : `s:${ref.topic}/${ref.name}:${ref.deadLetter}`;
}

/** entityLabel renders a ref the way Service Bus addresses it. */
export function entityLabel(ref: EntityRef): string {
  const base =
    ref.kind === "queue" ? ref.name : `${ref.topic}/Subscriptions/${ref.name}`;
  return ref.deadLetter ? `${base}/$DeadLetterQueue` : base;
}
