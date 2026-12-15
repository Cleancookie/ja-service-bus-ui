// Hand-written mirrors of the Go DTOs. The generated models in wailsjs/go are
// classes with a runtime constructor; these are plain shapes, which is all the
// UI needs and keeps reactive state cheap to copy.

export type EntityKind = "queue" | "subscription" | "history";

export interface EntityRef {
  namespace: string;
  kind: EntityKind;
  topic: string;
  name: string;
  deadLetter: boolean;
}

export type PropsKind = "namespace" | "topic" | "queue" | "subscription";

export interface PropsTarget {
  nsId: string;
  kind: PropsKind;
  topic: string;
  name: string;
}

/** One ARM resource as the service returned it. */
export interface PropsSection {
  title: string;
  resource: Record<string, unknown>;
}

export interface Counts {
  active: number;
  deadLetter: number;
  scheduled: number;
  transferred: number;
  transferDeadLetter: number;
  total: number;
}

export interface UpdateRelease {
  current: string;
  /** Empty when nothing has been released yet. */
  latest: string;
  newer: boolean;
  notes: string;
  url: string;
}

export interface AuthInfo {
  signedIn: boolean;
  account: string;
  tenantId: string;
  logPath: string;
}

export interface AzSubscription {
  id: string;
  name: string;
  tenantId: string;
}

export interface NamespaceInfo {
  id: string;
  name: string;
  fqdn: string;
  resourceGroup: string;
  location: string;
  sku: string;
}

export interface EntityNode {
  name: string;
  kind: "queue" | "topic" | "subscription";
  topic: string;
  status: string;
}

export interface Entities {
  queues: EntityNode[] | null;
  topics: EntityNode[] | null;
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
  auditId?: string;
  /** The source exactly as received, unparsed. */
  raw: string;
  /** Source values that could not be read, by field name. */
  unparsed?: Record<string, unknown>;
}

export interface PeekPage {
  messages: Message[] | null;
  nextSequence: number;
  exhausted: boolean;
}

export interface AuditPage {
  messages: Message[] | null;
  cursor: string;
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
  namespace: string;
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
  if (ref.kind === "history") return `${ref.namespace}|h:${ref.topic}`;
  return ref.kind === "queue"
    ? `${ref.namespace}|q:${ref.name}:${ref.deadLetter}`
    : `${ref.namespace}|s:${ref.topic}/${ref.name}:${ref.deadLetter}`;
}

/** entityLabel renders a ref the way Service Bus addresses it. */
export function entityLabel(ref: EntityRef): string {
  if (ref.kind === "history") return `${ref.topic}/History`;
  const base =
    ref.kind === "queue" ? ref.name : `${ref.topic}/Subscriptions/${ref.name}`;
  return ref.deadLetter ? `${base}/$DeadLetterQueue` : base;
}
