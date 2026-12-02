// Typed wrappers over the generated Wails bindings. The generated signatures
// use positional argN names and class return types; this module gives the rest
// of the app named arguments and the plain shapes from types.ts.

import * as App from "../../wailsjs/go/main/App";
import type {
  AuditPage,
  AuthInfo,
  AzSubscription,
  Counts,
  Entities,
  EntityNode,
  EntityRef,
  LockedBatch,
  Message,
  NamespaceInfo,
  OpResult,
  PeekPage,
  PropsSection,
  PropsTarget,
  PurgeResult,
  ResubmitOptions,
  Rule,
  SendOptions,
  TargetedResult,
  Template,
  UpdateRelease,
} from "./types";

const cast = <T,>(value: unknown): T => value as T;

export const version = () => App.Version();
export const checkUpdate = () => App.CheckUpdate().then(cast<UpdateRelease>);
export const downloadUpdate = () => App.DownloadUpdate().then(cast<UpdateRelease>);
export const applyUpdate = () => App.ApplyUpdate();

export const authStatus = () => App.AuthStatus().then(cast<AuthInfo>);
export const signIn = () => App.SignIn().then(cast<AuthInfo>);
export const signOut = () => App.SignOut().then(cast<AuthInfo>);

export const listSubscriptions = () =>
  App.ListSubscriptions().then(cast<AzSubscription[]>);
export const listNamespaces = (subscriptionId: string) =>
  App.ListNamespaces(subscriptionId).then(cast<NamespaceInfo[]>);
export const listEntities = (namespaceId: string) =>
  App.ListEntities(namespaceId).then(cast<Entities>);
export const listTopicSubscriptions = (namespaceId: string, topic: string) =>
  App.ListTopicSubscriptions(namespaceId, topic).then(cast<EntityNode[]>);
export const clearCache = () => App.ClearCache();
export const getCounts = (ref: EntityRef) =>
  App.GetCounts(cast<any>(ref)).then(cast<Counts>);

export const getProperties = (target: PropsTarget) =>
  App.GetProperties(cast<any>(target)).then(cast<PropsSection[]>);

export const listRules = (namespace: string, topic: string, subscription: string) =>
  App.ListRules(namespace, topic, subscription).then(cast<Rule[]>);

export const auditDatabases = () => App.AuditDatabases().then(cast<string[]>);
export const auditList = (db: string, topic: string, cursor: string, pageSize: number) =>
  App.AuditList(db, topic, cursor, pageSize).then(cast<AuditPage>);

export const peek = (ref: EntityRef, fromSequence: number, count: number) =>
  App.Peek(cast<any>(ref), fromSequence, count).then(cast<PeekPage>);

export const lock = (ref: EntityRef, count: number, waitSeconds: number) =>
  App.Lock(cast<any>(ref), count, waitSeconds).then(cast<LockedBatch>);

export const heldMessages = (ref: EntityRef) =>
  App.HeldMessages(cast<any>(ref)).then(cast<Message[]>);

export const settle = (
  ref: EntityRef,
  sequenceNumbers: number[],
  action: "complete" | "abandon" | "deadletter" | "defer",
  reason = "",
  description = "",
) =>
  App.Settle(cast<any>(ref), sequenceNumbers, action, reason, description).then(
    cast<OpResult>,
  );

export const renewLocks = (ref: EntityRef, sequenceNumbers: number[]) =>
  App.RenewLocks(cast<any>(ref), sequenceNumbers).then(cast<OpResult>);

export const releaseLocks = (ref: EntityRef) => App.ReleaseLocks(cast<any>(ref));

export const deleteMessages = (
  ref: EntityRef,
  sequenceNumbers: number[],
  scanLimit: number,
) =>
  App.DeleteMessages(cast<any>(ref), sequenceNumbers, scanLimit).then(
    cast<TargetedResult>,
  );

export const deadLetterMessages = (
  ref: EntityRef,
  sequenceNumbers: number[],
  scanLimit: number,
  reason: string,
  description: string,
) =>
  App.DeadLetterMessages(
    cast<any>(ref),
    sequenceNumbers,
    scanLimit,
    reason,
    description,
  ).then(cast<TargetedResult>);

export const resubmitMessages = (
  ref: EntityRef,
  sequenceNumbers: number[],
  opts: ResubmitOptions,
) =>
  App.ResubmitMessages(cast<any>(ref), sequenceNumbers, cast<any>(opts)).then(
    cast<TargetedResult>,
  );

export const purgeEntity = (
  ref: EntityRef,
  max: number,
  confirmation: string,
) =>
  App.PurgeEntity(cast<any>(ref), max, confirmation).then(cast<PurgeResult>);

export const sendMessage = (opts: SendOptions) =>
  App.SendMessage(cast<any>(opts));
export const sendBatch = (opts: SendOptions, count: number) =>
  App.SendBatch(cast<any>(opts), count);

export const cancelOperation = () => App.CancelOperation();

export const listTemplates = () => App.ListTemplates().then(cast<Template[]>);
export const saveTemplate = (tpl: Template) => App.SaveTemplate(cast<any>(tpl));
export const deleteTemplate = (name: string) => App.DeleteTemplate(name);

/** errorText pulls a readable line out of whatever the bridge rejected with. */
export function errorText(err: unknown): string {
  if (typeof err === "string") return err;
  if (err instanceof Error) return err.message;
  return String(err);
}
