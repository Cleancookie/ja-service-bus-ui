// Typed wrappers over the generated Wails bindings. The generated signatures
// use positional argN names and class return types; this module gives the rest
// of the app named arguments and the plain shapes from types.ts.

import * as App from "../../wailsjs/go/main/App";
import type {
  ConnectionInfo,
  EntityRef,
  LockedBatch,
  Message,
  Namespace,
  OpResult,
  PeekPage,
  Profile,
  PurgeResult,
  ResubmitOptions,
  Rule,
  SendOptions,
  TargetedResult,
  Template,
} from "./types";

const cast = <T,>(value: unknown): T => value as T;

export const status = () => App.Status().then(cast<ConnectionInfo>);
export const connect = (connString: string) =>
  App.Connect(connString).then(cast<ConnectionInfo>);
export const connectProfile = (name: string) =>
  App.ConnectProfile(name).then(cast<ConnectionInfo>);
export const disconnect = () => App.Disconnect().then(cast<ConnectionInfo>);

export const listNamespace = () => App.ListNamespace().then(cast<Namespace>);
export const listRules = (topic: string, subscription: string) =>
  App.ListRules(topic, subscription).then(cast<Rule[]>);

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

export const listProfiles = () => App.ListProfiles().then(cast<Profile[]>);
export const saveProfile = (
  name: string,
  namespace: string,
  connString: string,
  allowPlaintext: boolean,
) => App.SaveProfile(name, namespace, connString, allowPlaintext);
export const deleteProfile = (name: string) => App.DeleteProfile(name);

export const listTemplates = () => App.ListTemplates().then(cast<Template[]>);
export const saveTemplate = (tpl: Template) => App.SaveTemplate(cast<any>(tpl));
export const deleteTemplate = (name: string) => App.DeleteTemplate(name);

/** errorText pulls a readable line out of whatever the bridge rejected with. */
export function errorText(err: unknown): string {
  if (typeof err === "string") return err;
  if (err instanceof Error) return err.message;
  return String(err);
}
