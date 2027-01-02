/* eslint-disable */
/* tslint:disable */
// @ts-nocheck
/*
 * ---------------------------------------------------------------
 * ## THIS FILE WAS GENERATED VIA SWAGGER-TYPESCRIPT-API        ##
 * ##                                                           ##
 * ## AUTHOR: acacode                                           ##
 * ## SOURCE: https://github.com/acacode/swagger-typescript-api ##
 * ---------------------------------------------------------------
 */

export interface AgentServiceCreateAgentBody {
  title?: string;
  name?: string;
  description?: string;
  speech?: V1AgentSpeech;
  /** Omitted fields keep their values on update and use platform defaults on creation. */
  behavior?: V1AgentBehavior;
}

export interface AgentServicePreviewVoiceBody {
  speech?: V1AgentSpeech;
  text?: string;
  /** Reuse on transport retries. A duplicate returns AlreadyExists without another synthesis. */
  requestId?: string;
}

export interface AgentServicePublishAgentBody {
  /** @format int32 */
  expectedRevision?: number;
  comment?: string;
}

export interface AgentServiceRestoreAgentVersionBody {
  /** @format int32 */
  expectedRevision?: number;
}

export interface AgentServiceSetAgentArchivedBody {
  archived?: boolean;
}

export interface AgentServiceUpdateAgentBody {
  title?: string;
  name?: string;
  description?: string;
  /** @format int32 */
  expectedRevision?: number;
  speech?: V1AgentSpeech;
  /** Omitted fields keep their values on update and use platform defaults on creation. */
  behavior?: V1AgentBehavior;
}

export interface AgentServiceUpdateTestingLimitsBody {
  limits?: V1TestingLimits;
}

export interface IdentityServiceAcceptInvitationBody {
  invitationId?: string;
  token?: string;
}

export interface IdentityServiceChangeMemberRoleBody {
  role?: string;
}

export interface IdentityServiceCreateInvitationBody {
  email?: string;
  role?: string;
}

export interface IdentityServiceProposeOwnershipTransferBody {
  recipientId?: string;
  password?: string;
}

export interface IdentityServiceRequestOrganizationDeletionBody {
  name?: string;
  password?: string;
}

export interface IdentityServiceUpdateOrganizationBody {
  name?: string;
  timezone?: string;
}

export interface ScenarioServiceChangeScenarioLinkBody {
  agentId?: string;
  scenarioId?: string;
  /** connect, disconnect, set_default or clear_default. */
  action?: string;
}

/**
 * Explicit positive version numbers pin publications. Only tests allow
 * zero (saved draft) or an omitted agent (scenario logic only).
 */
export interface ScenarioServiceCheckLaunchBody {
  agentId?: string;
  scenarioId?: string;
  /** @format int32 */
  agentVersion?: number;
  /** @format int32 */
  scenarioVersion?: number;
  testOnly?: boolean;
}

export interface ScenarioServiceCreateScenarioBody {
  templateId?: string;
  title?: string;
  /**
   * Import. Use with template_id "custom". Empty source starts from a minimal
   * working example. Text that is not valid JSON is saved as a draft.
   */
  source?: string;
}

export interface ScenarioServiceDuplicateScenarioBody {
  title?: string;
  /** Local editor state, independent of later changes to the shared draft. */
  snapshot?: V1ScenarioSnapshot;
}

export interface ScenarioServicePreviewScenarioBody {
  /** @format int32 */
  expectedRevision?: number;
  values?: Record<string, string>;
  /** Optional agent draft in the same organization. */
  agentId?: string;
}

export interface ScenarioServicePublishScenarioBody {
  /**
   * The revision that was reviewed. A newer one must be reviewed again.
   * @format int32
   */
  expectedRevision?: number;
  comment?: string;
}

export interface ScenarioServiceRestoreScenarioVersionBody {
  /** @format int32 */
  expectedRevision?: number;
}

export interface ScenarioServiceSaveScenarioSourceBody {
  /** @format int32 */
  expectedRevision?: number;
  source?: string;
  /** Accept a change that makes the form unavailable. */
  confirmCustom?: boolean;
  /** Optional accompanying changes from the same editor. */
  title?: string;
  variables?: V1ScenarioVariables;
}

export interface ScenarioServiceSendSimulationEventBody {
  /** text, repeat or silence. */
  kind?: string;
  text?: string;
  /** Reuse this ID and position when retrying an event. */
  eventId?: string;
  /** @format int64 */
  expectedPosition?: number;
}

export interface ScenarioServiceSetScenarioArchivedBody {
  archived?: boolean;
}

/** Selects a configuration like CheckLaunchRequest and fixes it with the data. */
export interface ScenarioServiceStartSimulationBody {
  agentId?: string;
  scenarioId?: string;
  /** @format int32 */
  agentVersion?: number;
  /** @format int32 */
  scenarioVersion?: number;
  testOnly?: boolean;
  values?: Record<string, string>;
}

export interface ScenarioServiceUpdateScenarioBody {
  /** @format int32 */
  expectedRevision?: number;
  title?: string;
  texts?: V1ScenarioTexts;
  /** Omit to keep the existing definitions. An empty list clears them. */
  variables?: V1ScenarioVariables;
  /** Keyed by finish node ID. Omitted nodes keep their results. */
  results?: Record<string, V1ScenarioResult>;
  /** Form only. Empty preserves the current mode. */
  mode?: string;
}

export interface ProtobufAny {
  "@type"?: string;
  [key: string]: any;
}

export interface RpcStatus {
  /** @format int32 */
  code?: number;
  message?: string;
  details?: ProtobufAny[];
}

export type V1AcceptInvitationResponse = object;

export type V1AcceptOwnershipTransferResponse = object;

export interface V1Agent {
  id?: string;
  title?: string;
  name?: string;
  description?: string;
  /** @format int32 */
  revision?: number;
  status?: string;
  speech?: V1AgentSpeech;
  /** Omitted fields keep their values on update and use platform defaults on creation. */
  behavior?: V1AgentBehavior;
  /** @format date-time */
  updatedAt?: string;
  /** Display name, empty if the member is not visible. */
  updatedBy?: string;
  published?: V1AgentVersion;
  hasUnpublishedChanges?: boolean;
  /** @format int32 */
  scenarioCount?: number;
}

/** Omitted fields keep their values on update and use platform defaults on creation. */
export interface V1AgentBehavior {
  allowInterruption?: boolean;
  /**
   * 1–60, default 15
   * @format int32
   */
  responseTimeoutSeconds?: number;
  /**
   * 1–60, default 5
   * @format int32
   */
  maxDurationMinutes?: number;
  /** Hybrid only, up to 4096 characters */
  classificationContext?: string;
}

export interface V1AgentModel {
  id?: string;
  kind?: string;
  language?: string;
  unit?: string;
  streaming?: boolean;
  unavailableReason?: string;
  voices?: V1ModelVoice[];
  speedPercent?: V1ParameterRange;
  pitchSemitones?: V1ParameterRange;
}

export interface V1AgentSpeech {
  language?: string;
  voice?: string;
  asr?: string;
  tts?: string;
  llm?: string;
  /** @format int32 */
  speedPercent?: number;
  /** @format int32 */
  pitchSemitones?: number;
}

export interface V1AgentVersion {
  /** @format int32 */
  number?: number;
  name?: string;
  speech?: V1AgentSpeech;
  /** Omitted fields keep their values on update and use platform defaults on creation. */
  behavior?: V1AgentBehavior;
  author?: string;
  /** @format date-time */
  publishedAt?: string;
  comment?: string;
}

export interface V1AuditEvent {
  id?: string;
  organizationId?: string;
  /** Empty for a deleted account or a system action. */
  actorId?: string;
  action?: string;
  objectType?: string;
  objectId?: string;
  /** @format date-time */
  occurredAt?: string;
  success?: boolean;
  /** @format int32 */
  objectVersion?: number;
  linkedScenarioId?: string;
}

export type V1ChangeMemberRoleResponse = object;

export interface V1ChangePasswordRequest {
  currentPassword?: string;
  newPassword?: string;
}

export type V1ChangePasswordResponse = object;

export type V1ChangeScenarioLinkResponse = object;

export interface V1CheckLaunchResponse {
  mode?: string;
  language?: string;
  /** @format int32 */
  agentRevision?: number;
  /** @format int32 */
  scenarioRevision?: number;
  /** Declarations for the test data form of this scenario version. */
  variables?: V1ScenarioVariables;
}

export interface V1CreateAgentResponse {
  agent?: V1Agent;
}

export interface V1CreateInvitationResponse {
  invitation?: V1Invitation;
}

export interface V1CreateOrganizationRequest {
  name?: string;
  timezone?: string;
}

export interface V1CreateOrganizationResponse {
  organization?: V1Organization;
}

export interface V1CreateScenarioResponse {
  scenario?: V1Scenario;
}

export type V1DeclineOwnershipTransferResponse = object;

export interface V1DeleteAccountRequest {
  password?: string;
}

export type V1DeleteAccountResponse = object;

export type V1DeleteAgentResponse = object;

export type V1DeleteScenarioResponse = object;

export interface V1DuplicateScenarioResponse {
  scenario?: V1Scenario;
}

export interface V1GetAgentResponse {
  agent?: V1Agent;
  /** Compatibility of the saved settings with the current organization catalog. */
  compatible?: boolean;
}

export interface V1GetAgentVersionResponse {
  version?: V1AgentVersion;
}

export interface V1GetModelCatalogResponse {
  models?: V1AgentModel[];
}

export interface V1GetOrganizationResponse {
  organization?: V1Organization;
}

export interface V1GetOwnershipTransferResponse {
  transfer?: V1OwnershipTransfer;
}

export interface V1GetProfileResponse {
  name?: string;
  email?: string;
}

export interface V1GetScenarioResponse {
  scenario?: V1Scenario;
}

export interface V1GetScenarioVersionResponse {
  /** Immutable configuration fixed by one release. */
  version?: V1ScenarioVersion;
}

export interface V1GetTestingUsageResponse {
  limits?: V1TestingLimits;
  usage?: V1TestingUsage[];
}

export interface V1GetVoiceSampleResponse {
  /** @format byte */
  wav?: Blob;
}

export interface V1Invitation {
  id?: string;
  organizationId?: string;
  organizationName?: string;
  email?: string;
  role?: string;
  /** @format date-time */
  expiresAt?: string;
}

export interface V1LaunchOption {
  agentId?: string;
  scenarioId?: string;
  agentTitle?: string;
  scenarioTitle?: string;
  /** @format int32 */
  agentVersion?: number;
  /** @format int32 */
  scenarioVersion?: number;
  isDefault?: boolean;
}

export type V1LeaveOrganizationResponse = object;

export interface V1ListAgentsResponse {
  agents?: V1Agent[];
}

export interface V1ListAuditEventsResponse {
  events?: V1AuditEvent[];
  nextPageToken?: string;
}

export interface V1ListIncomingInvitationsResponse {
  invitations?: V1Invitation[];
}

export interface V1ListInvitationsResponse {
  invitations?: V1Invitation[];
}

export interface V1ListLaunchOptionsResponse {
  options?: V1LaunchOption[];
  canTestDrafts?: boolean;
}

export interface V1ListMembersResponse {
  members?: V1Member[];
}

export interface V1ListOrganizationsResponse {
  organizations?: V1Organization[];
}

export interface V1ListScenarioLinksResponse {
  links?: V1ScenarioLink[];
}

export interface V1ListScenariosResponse {
  scenarios?: V1Scenario[];
  templates?: V1ScenarioTemplate[];
}

export interface V1ListSessionsResponse {
  sessions?: V1UserSession[];
}

export interface V1LoginRequest {
  email?: string;
  password?: string;
}

export type V1LoginResponse = object;

export type V1LogoutAllResponse = object;

export type V1LogoutResponse = object;

export interface V1Member {
  userId?: string;
  name?: string;
  email?: string;
  role?: string;
}

export interface V1ModelVoice {
  id?: string;
  name?: string;
  hasSample?: boolean;
}

export interface V1Organization {
  id?: string;
  name?: string;
  timezone?: string;
  role?: string;
  status?: string;
}

export interface V1OwnershipTransfer {
  id?: string;
  recipientId?: string;
  /** @format date-time */
  expiresAt?: string;
}

export interface V1ParameterRange {
  /** @format int32 */
  min?: number;
  /** @format int32 */
  max?: number;
}

export interface V1PingResponse {
  status?: string;
  service?: string;
}

export interface V1PreviewScenarioResponse {
  replies?: Record<string, string>;
  step?: string;
  field?: string;
  problem?: string;
  warnings?: V1ScenarioDiagnostic[];
}

export interface V1PreviewVoiceResponse {
  /** @format byte */
  wav?: Blob;
}

export interface V1ProposeOwnershipTransferResponse {
  transfer?: V1OwnershipTransfer;
}

export interface V1PublishAgentResponse {
  agent?: V1Agent;
}

export interface V1PublishScenarioResponse {
  scenario?: V1Scenario;
}

export interface V1RegisterRequest {
  name?: string;
  email?: string;
  password?: string;
}

export type V1RegisterResponse = object;

export type V1RemoveMemberResponse = object;

export type V1RequestOrganizationDeletionResponse = object;

export interface V1RequestPasswordResetRequest {
  email?: string;
}

export type V1RequestPasswordResetResponse = object;

export interface V1ResendInvitationResponse {
  invitation?: V1Invitation;
}

export interface V1ResendVerificationRequest {
  email?: string;
}

export type V1ResendVerificationResponse = object;

export interface V1ResetPasswordRequest {
  token?: string;
  newPassword?: string;
}

export type V1ResetPasswordResponse = object;

export interface V1RestoreAgentVersionResponse {
  agent?: V1Agent;
}

export type V1RestoreOrganizationResponse = object;

export interface V1RestoreScenarioVersionResponse {
  scenario?: V1Scenario;
}

export type V1RevokeInvitationResponse = object;

export type V1RevokeOwnershipTransferResponse = object;

export type V1RevokeSessionResponse = object;

export interface V1SaveScenarioSourceResponse {
  scenario?: V1Scenario;
  /** Nothing was saved. Repeat with confirm_custom or create a copy. */
  requiresConfirmation?: boolean;
}

export interface V1Scenario {
  id?: string;
  title?: string;
  templateId?: string;
  mode?: string;
  status?: string;
  /** @format int32 */
  version?: number;
  /** @format int32 */
  agentCount?: number;
  /** @format int32 */
  revision?: number;
  texts?: V1ScenarioTexts;
  variables?: V1ScenarioVariables;
  results?: Record<string, V1ScenarioResult>;
  /**
   * JSON shown in the editor: the graph plus editor metadata under "editor".
   * Text that is not a usable graph is returned exactly as it was saved.
   */
  source?: string;
  /**
   * False when the structure differs from the template or source is invalid.
   * The form fields are then empty and UpdateScenario accepts no texts.
   */
  formAvailable?: boolean;
  /** True when source could not be parsed. Execution stays blocked. */
  sourceInvalid?: boolean;
  /** Included on draft reads and writes, omitted in list summaries. */
  validation?: V1ScenarioValidation;
  /** @format date-time */
  updatedAt?: string;
  /** Display name, empty if the member is not visible. */
  updatedBy?: string;
  /** Current publication. Version is its number, zero before the first release. */
  published?: V1ScenarioVersion;
  /** Set once the scenario has a publication. Omitted in list summaries. */
  hasUnpublishedChanges?: boolean;
}

export interface V1ScenarioDiagnostic {
  step?: string;
  field?: string;
  message?: string;
}

export interface V1ScenarioLink {
  agentId?: string;
  scenarioId?: string;
  agentTitle?: string;
  scenarioTitle?: string;
  connected?: boolean;
  isDefault?: boolean;
  incompatibility?: string;
}

export interface V1ScenarioResult {
  code?: string;
  name?: string;
}

/** Local editor state, independent of later changes to the shared draft. */
export interface V1ScenarioSnapshot {
  source?: string;
  /** Required. Send an empty collection for a draft without variables. */
  variables?: V1ScenarioVariables;
  /** Form edits on top of the last source loaded by the editor. */
  texts?: V1ScenarioTexts;
  results?: Record<string, V1ScenarioResult>;
  mode?: string;
}

export interface V1ScenarioTemplate {
  id?: string;
  title?: string;
}

export interface V1ScenarioTexts {
  greeting?: string;
  question?: string;
  clarification?: string;
  agreement?: string;
  refusal?: string;
  undecided?: string;
}

export interface V1ScenarioValidation {
  /** Structural admission only. Execution also requires successful substitution. */
  canPublish?: boolean;
  error?: V1ScenarioDiagnostic;
  warnings?: V1ScenarioDiagnostic[];
}

export interface V1ScenarioVariable {
  name?: string;
  description?: string;
  /** text, number, rubles, date (YYYY-MM-DD), time (HH:MM). */
  type?: string;
  required?: boolean;
  example?: string;
  defaultValue?: string;
}

export interface V1ScenarioVariables {
  items?: V1ScenarioVariable[];
}

/** Immutable configuration fixed by one release. */
export interface V1ScenarioVersion {
  /** @format int32 */
  number?: number;
  mode?: string;
  language?: string;
  /** Key of the graph in the voice path. Unique in the organization. */
  graphId?: string;
  /** Graph JSON exactly as released, without editor metadata. */
  source?: string;
  variables?: V1ScenarioVariables;
  results?: Record<string, V1ScenarioResult>;
  /** Display name, empty if the author is no longer a member. */
  author?: string;
  /** @format date-time */
  publishedAt?: string;
  comment?: string;
}

export interface V1SendSimulationEventResponse {
  /** The agent reply after an event. An empty id means the test has ended. */
  simulation?: V1Simulation;
}

export type V1SetAgentArchivedResponse = object;

export type V1SetScenarioArchivedResponse = object;

/** The agent reply after an event. An empty id means the test has ended. */
export interface V1Simulation {
  id?: string;
  text?: string;
  /** Empty while awaiting an answer: finish, max_steps, max_clarifications or no_response. */
  outcome?: string;
  intent?: string;
  result?: V1ScenarioResult;
  /** @format int64 */
  position?: number;
  modelFailed?: boolean;
  /** Technical diagnostics without secrets. Omitted for viewers. */
  debug?: V1SimulationDebug;
}

export interface V1SimulationDebug {
  /** Initial step followed by each accepted transition. */
  path?: V1SimulationDebugStep[];
  currentStep?: string;
  nextSteps?: V1SimulationDebugNext[];
  intent?: string;
  /** start, rule, model, model_failed, repeat or silence. */
  decisionSource?: string;
  variables?: V1SimulationDebugVariable[];
  errors?: V1SimulationDebugIssue[];
  /** @format int64 */
  durationMs?: number;
}

export interface V1SimulationDebugIssue {
  /** @format int64 */
  position?: number;
  /** model_failed, no_response, max_clarifications or max_steps. */
  code?: string;
  message?: string;
}

export interface V1SimulationDebugNext {
  intent?: string;
  step?: string;
}

export interface V1SimulationDebugStep {
  /** @format int64 */
  position?: number;
  fromStep?: string;
  /** Empty when a limit stopped the dialogue outside the graph. */
  step?: string;
  outcome?: string;
  intent?: string;
  decisionSource?: string;
  errors?: string[];
  /** @format int64 */
  durationMs?: number;
}

export interface V1SimulationDebugVariable {
  name?: string;
  value?: string;
}

export interface V1StartSimulationResponse {
  /** Absent when the data were rejected before the first reply. */
  simulation?: V1Simulation;
  problem?: V1ScenarioDiagnostic;
}

export type V1StopSimulationResponse = object;

export interface V1TestingLimits {
  /** @format int32 */
  agents?: number;
  /** @format int32 */
  scenarios?: number;
  /** @format int32 */
  simulations?: number;
  /**
   * Absent means unlimited. Zero disables the operation.
   * @format int64
   */
  characters?: string;
  /** @format int64 */
  tokens?: string;
}

export interface V1TestingUsage {
  purpose?: string;
  model?: string;
  unit?: string;
  /** @format int64 */
  quantity?: string;
  /** Absent if any operation has no known cost. */
  costRub?: string;
}

export interface V1UpdateAgentResponse {
  agent?: V1Agent;
}

export interface V1UpdateOrganizationResponse {
  organization?: V1Organization;
}

export interface V1UpdateProfileRequest {
  name?: string;
}

export type V1UpdateProfileResponse = object;

export interface V1UpdateScenarioResponse {
  scenario?: V1Scenario;
}

export type V1UpdateTestingLimitsResponse = object;

export interface V1UserSession {
  id?: string;
  device?: string;
  browser?: string;
  /** @format date-time */
  lastActiveAt?: string;
  current?: boolean;
}

export interface V1VerifyEmailRequest {
  token?: string;
}

export type V1VerifyEmailResponse = object;

export type QueryParamsType = Record<string | number, any>;
export type ResponseFormat = keyof Omit<Body, "body" | "bodyUsed">;

export interface FullRequestParams extends Omit<RequestInit, "body"> {
  /** set parameter to `true` for call `securityWorker` for this request */
  secure?: boolean;
  /** request path */
  path: string;
  /** content type of request body */
  type?: ContentType;
  /** query params */
  query?: QueryParamsType;
  /** format of response (i.e. response.json() -> format: "json") */
  format?: ResponseFormat;
  /** request body */
  body?: unknown;
  /** base url */
  baseUrl?: string;
  /** request cancellation token */
  cancelToken?: CancelToken;
}

export type RequestParams = Omit<
  FullRequestParams,
  "body" | "method" | "query" | "path"
>;

export interface ApiConfig<SecurityDataType = unknown> {
  baseUrl?: string;
  baseApiParams?: Omit<RequestParams, "baseUrl" | "cancelToken" | "signal">;
  securityWorker?: (
    securityData: SecurityDataType | null,
  ) => Promise<RequestParams | void> | RequestParams | void;
  customFetch?: typeof fetch;
}

export interface HttpResponse<D extends unknown, E extends unknown = unknown>
  extends Response {
  data: D;
  error: E;
}

type CancelToken = Symbol | string | number;

export enum ContentType {
  Json = "application/json",
  JsonApi = "application/vnd.api+json",
  FormData = "multipart/form-data",
  UrlEncoded = "application/x-www-form-urlencoded",
  Text = "text/plain",
}

export class HttpClient<SecurityDataType = unknown> {
  public baseUrl: string = "";
  private securityData: SecurityDataType | null = null;
  private securityWorker?: ApiConfig<SecurityDataType>["securityWorker"];
  private abortControllers = new Map<CancelToken, AbortController>();
  private customFetch = (...fetchParams: Parameters<typeof fetch>) =>
    fetch(...fetchParams);

  private baseApiParams: RequestParams = {
    credentials: "same-origin",
    headers: {},
    redirect: "follow",
    referrerPolicy: "no-referrer",
  };

  constructor(apiConfig: ApiConfig<SecurityDataType> = {}) {
    Object.assign(this, apiConfig);
  }

  public setSecurityData = (data: SecurityDataType | null) => {
    this.securityData = data;
  };

  protected encodeQueryParam(key: string, value: any) {
    const encodedKey = encodeURIComponent(key);
    return `${encodedKey}=${encodeURIComponent(typeof value === "number" ? value : `${value}`)}`;
  }

  protected addQueryParam(query: QueryParamsType, key: string) {
    return this.encodeQueryParam(key, query[key]);
  }

  protected addArrayQueryParam(query: QueryParamsType, key: string) {
    const value = query[key];
    return value.map((v: any) => this.encodeQueryParam(key, v)).join("&");
  }

  protected toQueryString(rawQuery?: QueryParamsType): string {
    const query = rawQuery || {};
    const keys = Object.keys(query).filter(
      (key) => "undefined" !== typeof query[key],
    );
    return keys
      .map((key) =>
        Array.isArray(query[key])
          ? this.addArrayQueryParam(query, key)
          : this.addQueryParam(query, key),
      )
      .join("&");
  }

  protected addQueryParams(rawQuery?: QueryParamsType): string {
    const queryString = this.toQueryString(rawQuery);
    return queryString ? `?${queryString}` : "";
  }

  private contentFormatters: Record<ContentType, (input: any) => any> = {
    [ContentType.Json]: (input: any) =>
      input !== null && (typeof input === "object" || typeof input === "string")
        ? JSON.stringify(input)
        : input,
    [ContentType.JsonApi]: (input: any) =>
      input !== null && (typeof input === "object" || typeof input === "string")
        ? JSON.stringify(input)
        : input,
    [ContentType.Text]: (input: any) =>
      input !== null && typeof input !== "string"
        ? JSON.stringify(input)
        : input,
    [ContentType.FormData]: (input: any) => {
      if (input instanceof FormData) {
        return input;
      }

      return Object.keys(input || {}).reduce((formData, key) => {
        const property = input[key];
        formData.append(
          key,
          property instanceof Blob
            ? property
            : typeof property === "object" && property !== null
              ? JSON.stringify(property)
              : `${property}`,
        );
        return formData;
      }, new FormData());
    },
    [ContentType.UrlEncoded]: (input: any) => this.toQueryString(input),
  };

  protected mergeRequestParams(
    params1: RequestParams,
    params2?: RequestParams,
  ): RequestParams {
    return {
      ...this.baseApiParams,
      ...params1,
      ...(params2 || {}),
      headers: {
        ...(this.baseApiParams.headers || {}),
        ...(params1.headers || {}),
        ...((params2 && params2.headers) || {}),
      },
    };
  }

  protected createAbortSignal = (
    cancelToken: CancelToken,
  ): AbortSignal | undefined => {
    if (this.abortControllers.has(cancelToken)) {
      const abortController = this.abortControllers.get(cancelToken);
      if (abortController) {
        return abortController.signal;
      }
      return void 0;
    }

    const abortController = new AbortController();
    this.abortControllers.set(cancelToken, abortController);
    return abortController.signal;
  };

  public abortRequest = (cancelToken: CancelToken) => {
    const abortController = this.abortControllers.get(cancelToken);

    if (abortController) {
      abortController.abort();
      this.abortControllers.delete(cancelToken);
    }
  };

  public request = async <T = any, E = any>({
    body,
    secure,
    path,
    type,
    query,
    format,
    baseUrl,
    cancelToken,
    ...params
  }: FullRequestParams): Promise<HttpResponse<T, E>> => {
    const secureParams =
      ((typeof secure === "boolean" ? secure : this.baseApiParams.secure) &&
        this.securityWorker &&
        (await this.securityWorker(this.securityData))) ||
      {};
    const requestParams = this.mergeRequestParams(params, secureParams);
    const queryString = query && this.toQueryString(query);
    const payloadFormatter = this.contentFormatters[type || ContentType.Json];
    const responseFormat = format || requestParams.format;

    return this.customFetch(
      `${baseUrl || this.baseUrl || ""}${path}${queryString ? `?${queryString}` : ""}`,
      {
        ...requestParams,
        headers: {
          ...(requestParams.headers || {}),
          ...(type && type !== ContentType.FormData
            ? { "Content-Type": type }
            : {}),
        },
        signal:
          (cancelToken
            ? this.createAbortSignal(cancelToken)
            : requestParams.signal) || null,
        body:
          typeof body === "undefined" || body === null
            ? null
            : payloadFormatter(body),
      },
    ).then(async (response) => {
      const r = response as HttpResponse<T, E>;
      r.data = null as unknown as T;
      r.error = null as unknown as E;

      const responseToParse = responseFormat ? response.clone() : response;
      const data = !responseFormat
        ? r
        : await responseToParse[responseFormat]()
            .then((data) => {
              if (r.ok) {
                r.data = data;
              } else {
                r.error = data;
              }
              return r;
            })
            .catch((e) => {
              r.error = e;
              return r;
            });

      if (cancelToken) {
        this.abortControllers.delete(cancelToken);
      }

      if (!response.ok) throw data;
      return data;
    });
  };
}

/**
 * @title Voice AI Platform API
 * @version 1.0.0
 *
 * Public HTTP API for the Voice AI Platform.
 */
export class Api<
  SecurityDataType extends unknown,
> extends HttpClient<SecurityDataType> {
  api = {
    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceChangePassword
     * @request POST:/api/v1/identity/change-password
     */
    identityServiceChangePassword: (
      body: V1ChangePasswordRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1ChangePasswordResponse, RpcStatus>({
        path: `/api/v1/identity/change-password`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceDeleteAccount
     * @request POST:/api/v1/identity/delete-account
     */
    identityServiceDeleteAccount: (
      body: V1DeleteAccountRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1DeleteAccountResponse, RpcStatus>({
        path: `/api/v1/identity/delete-account`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceListIncomingInvitations
     * @request GET:/api/v1/identity/invitations
     */
    identityServiceListIncomingInvitations: (params: RequestParams = {}) =>
      this.request<V1ListIncomingInvitationsResponse, RpcStatus>({
        path: `/api/v1/identity/invitations`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceLogin
     * @request POST:/api/v1/identity/login
     */
    identityServiceLogin: (body: V1LoginRequest, params: RequestParams = {}) =>
      this.request<V1LoginResponse, RpcStatus>({
        path: `/api/v1/identity/login`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceLogout
     * @request POST:/api/v1/identity/logout
     */
    identityServiceLogout: (params: RequestParams = {}) =>
      this.request<V1LogoutResponse, RpcStatus>({
        path: `/api/v1/identity/logout`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceLogoutAll
     * @request POST:/api/v1/identity/logout-all
     */
    identityServiceLogoutAll: (params: RequestParams = {}) =>
      this.request<V1LogoutAllResponse, RpcStatus>({
        path: `/api/v1/identity/logout-all`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceGetProfile
     * @request GET:/api/v1/identity/profile
     */
    identityServiceGetProfile: (params: RequestParams = {}) =>
      this.request<V1GetProfileResponse, RpcStatus>({
        path: `/api/v1/identity/profile`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceUpdateProfile
     * @request PATCH:/api/v1/identity/profile
     */
    identityServiceUpdateProfile: (
      body: V1UpdateProfileRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1UpdateProfileResponse, RpcStatus>({
        path: `/api/v1/identity/profile`,
        method: "PATCH",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRegister
     * @request POST:/api/v1/identity/register
     */
    identityServiceRegister: (
      body: V1RegisterRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1RegisterResponse, RpcStatus>({
        path: `/api/v1/identity/register`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRequestPasswordReset
     * @request POST:/api/v1/identity/request-password-reset
     */
    identityServiceRequestPasswordReset: (
      body: V1RequestPasswordResetRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1RequestPasswordResetResponse, RpcStatus>({
        path: `/api/v1/identity/request-password-reset`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceResendVerification
     * @request POST:/api/v1/identity/resend-verification
     */
    identityServiceResendVerification: (
      body: V1ResendVerificationRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1ResendVerificationResponse, RpcStatus>({
        path: `/api/v1/identity/resend-verification`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceResetPassword
     * @request POST:/api/v1/identity/reset-password
     */
    identityServiceResetPassword: (
      body: V1ResetPasswordRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1ResetPasswordResponse, RpcStatus>({
        path: `/api/v1/identity/reset-password`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceListSessions
     * @request GET:/api/v1/identity/sessions
     */
    identityServiceListSessions: (params: RequestParams = {}) =>
      this.request<V1ListSessionsResponse, RpcStatus>({
        path: `/api/v1/identity/sessions`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRevokeSession
     * @request DELETE:/api/v1/identity/sessions/{id}
     */
    identityServiceRevokeSession: (id: string, params: RequestParams = {}) =>
      this.request<V1RevokeSessionResponse, RpcStatus>({
        path: `/api/v1/identity/sessions/${id}`,
        method: "DELETE",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceVerifyEmail
     * @request POST:/api/v1/identity/verify-email
     */
    identityServiceVerifyEmail: (
      body: V1VerifyEmailRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1VerifyEmailResponse, RpcStatus>({
        path: `/api/v1/identity/verify-email`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceListOrganizations
     * @request GET:/api/v1/organizations
     */
    identityServiceListOrganizations: (params: RequestParams = {}) =>
      this.request<V1ListOrganizationsResponse, RpcStatus>({
        path: `/api/v1/organizations`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceCreateOrganization
     * @request POST:/api/v1/organizations
     */
    identityServiceCreateOrganization: (
      body: V1CreateOrganizationRequest,
      params: RequestParams = {},
    ) =>
      this.request<V1CreateOrganizationResponse, RpcStatus>({
        path: `/api/v1/organizations`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceGetOrganization
     * @request GET:/api/v1/organizations/{organizationId}
     */
    identityServiceGetOrganization: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1GetOrganizationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceUpdateOrganization
     * @request PATCH:/api/v1/organizations/{organizationId}
     */
    identityServiceUpdateOrganization: (
      organizationId: string,
      body: IdentityServiceUpdateOrganizationBody,
      params: RequestParams = {},
    ) =>
      this.request<V1UpdateOrganizationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}`,
        method: "PATCH",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceListAgents
     * @request GET:/api/v1/organizations/{organizationId}/agents
     */
    agentServiceListAgents: (
      organizationId: string,
      query?: {
        archived?: boolean;
      },
      params: RequestParams = {},
    ) =>
      this.request<V1ListAgentsResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents`,
        method: "GET",
        query: query,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceCreateAgent
     * @request POST:/api/v1/organizations/{organizationId}/agents
     */
    agentServiceCreateAgent: (
      organizationId: string,
      body: AgentServiceCreateAgentBody,
      params: RequestParams = {},
    ) =>
      this.request<V1CreateAgentResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceGetAgent
     * @request GET:/api/v1/organizations/{organizationId}/agents/{agentId}
     */
    agentServiceGetAgent: (
      organizationId: string,
      agentId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1GetAgentResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents/${agentId}`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceDeleteAgent
     * @request DELETE:/api/v1/organizations/{organizationId}/agents/{agentId}
     */
    agentServiceDeleteAgent: (
      organizationId: string,
      agentId: string,
      query?: {
        /**
         * Revision of the draft confirmed for permanent deletion.
         * @format int32
         */
        expectedRevision?: number;
      },
      params: RequestParams = {},
    ) =>
      this.request<V1DeleteAgentResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents/${agentId}`,
        method: "DELETE",
        query: query,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceUpdateAgent
     * @request PUT:/api/v1/organizations/{organizationId}/agents/{agentId}
     */
    agentServiceUpdateAgent: (
      organizationId: string,
      agentId: string,
      body: AgentServiceUpdateAgentBody,
      params: RequestParams = {},
    ) =>
      this.request<V1UpdateAgentResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents/${agentId}`,
        method: "PUT",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceSetAgentArchived
     * @request POST:/api/v1/organizations/{organizationId}/agents/{agentId}/archive
     */
    agentServiceSetAgentArchived: (
      organizationId: string,
      agentId: string,
      body: AgentServiceSetAgentArchivedBody,
      params: RequestParams = {},
    ) =>
      this.request<V1SetAgentArchivedResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents/${agentId}/archive`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServicePublishAgent
     * @request POST:/api/v1/organizations/{organizationId}/agents/{agentId}/publish
     */
    agentServicePublishAgent: (
      organizationId: string,
      agentId: string,
      body: AgentServicePublishAgentBody,
      params: RequestParams = {},
    ) =>
      this.request<V1PublishAgentResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents/${agentId}/publish`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceGetAgentVersion
     * @request GET:/api/v1/organizations/{organizationId}/agents/{agentId}/versions/{number}
     */
    agentServiceGetAgentVersion: (
      organizationId: string,
      agentId: string,
      number: number,
      params: RequestParams = {},
    ) =>
      this.request<V1GetAgentVersionResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents/${agentId}/versions/${number}`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceRestoreAgentVersion
     * @request POST:/api/v1/organizations/{organizationId}/agents/{agentId}/versions/{number}/restore
     */
    agentServiceRestoreAgentVersion: (
      organizationId: string,
      agentId: string,
      number: number,
      body: AgentServiceRestoreAgentVersionBody,
      params: RequestParams = {},
    ) =>
      this.request<V1RestoreAgentVersionResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/agents/${agentId}/versions/${number}/restore`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceListAuditEvents
     * @request GET:/api/v1/organizations/{organizationId}/audit
     */
    identityServiceListAuditEvents: (
      organizationId: string,
      query?: {
        /**
         * Defaults to 50, maximum 100.
         * @format int32
         */
        pageSize?: number;
        pageToken?: string;
      },
      params: RequestParams = {},
    ) =>
      this.request<V1ListAuditEventsResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/audit`,
        method: "GET",
        query: query,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceListInvitations
     * @request GET:/api/v1/organizations/{organizationId}/invitations
     */
    identityServiceListInvitations: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1ListInvitationsResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/invitations`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceCreateInvitation
     * @request POST:/api/v1/organizations/{organizationId}/invitations
     */
    identityServiceCreateInvitation: (
      organizationId: string,
      body: IdentityServiceCreateInvitationBody,
      params: RequestParams = {},
    ) =>
      this.request<V1CreateInvitationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/invitations`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceAcceptInvitation
     * @request POST:/api/v1/organizations/{organizationId}/invitations/accept
     */
    identityServiceAcceptInvitation: (
      organizationId: string,
      body: IdentityServiceAcceptInvitationBody,
      params: RequestParams = {},
    ) =>
      this.request<V1AcceptInvitationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/invitations/accept`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRevokeInvitation
     * @request DELETE:/api/v1/organizations/{organizationId}/invitations/{invitationId}
     */
    identityServiceRevokeInvitation: (
      organizationId: string,
      invitationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1RevokeInvitationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/invitations/${invitationId}`,
        method: "DELETE",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceResendInvitation
     * @request POST:/api/v1/organizations/{organizationId}/invitations/{invitationId}/resend
     */
    identityServiceResendInvitation: (
      organizationId: string,
      invitationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1ResendInvitationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/invitations/${invitationId}/resend`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceCheckLaunch
     * @request POST:/api/v1/organizations/{organizationId}/launch-check
     */
    scenarioServiceCheckLaunch: (
      organizationId: string,
      body: ScenarioServiceCheckLaunchBody,
      params: RequestParams = {},
    ) =>
      this.request<V1CheckLaunchResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/launch-check`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceListLaunchOptions
     * @request GET:/api/v1/organizations/{organizationId}/launch-options
     */
    scenarioServiceListLaunchOptions: (
      organizationId: string,
      query?: {
        agentId?: string;
        scenarioId?: string;
      },
      params: RequestParams = {},
    ) =>
      this.request<V1ListLaunchOptionsResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/launch-options`,
        method: "GET",
        query: query,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceLeaveOrganization
     * @request POST:/api/v1/organizations/{organizationId}/leave
     */
    identityServiceLeaveOrganization: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1LeaveOrganizationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/leave`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceListMembers
     * @request GET:/api/v1/organizations/{organizationId}/members
     */
    identityServiceListMembers: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1ListMembersResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/members`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRemoveMember
     * @request DELETE:/api/v1/organizations/{organizationId}/members/{userId}
     */
    identityServiceRemoveMember: (
      organizationId: string,
      userId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1RemoveMemberResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/members/${userId}`,
        method: "DELETE",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceChangeMemberRole
     * @request PATCH:/api/v1/organizations/{organizationId}/members/{userId}
     */
    identityServiceChangeMemberRole: (
      organizationId: string,
      userId: string,
      body: IdentityServiceChangeMemberRoleBody,
      params: RequestParams = {},
    ) =>
      this.request<V1ChangeMemberRoleResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/members/${userId}`,
        method: "PATCH",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceGetModelCatalog
     * @request GET:/api/v1/organizations/{organizationId}/model-catalog
     */
    agentServiceGetModelCatalog: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1GetModelCatalogResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/model-catalog`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceGetVoiceSample
     * @request GET:/api/v1/organizations/{organizationId}/model-catalog/{tts}/voices/{voice}/sample
     */
    agentServiceGetVoiceSample: (
      organizationId: string,
      tts: string,
      voice: string,
      params: RequestParams = {},
    ) =>
      this.request<V1GetVoiceSampleResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/model-catalog/${tts}/voices/${voice}/sample`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceProposeOwnershipTransfer
     * @request POST:/api/v1/organizations/{organizationId}/ownership-transfers
     */
    identityServiceProposeOwnershipTransfer: (
      organizationId: string,
      body: IdentityServiceProposeOwnershipTransferBody,
      params: RequestParams = {},
    ) =>
      this.request<V1ProposeOwnershipTransferResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/ownership-transfers`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceGetOwnershipTransfer
     * @request GET:/api/v1/organizations/{organizationId}/ownership-transfers/current
     */
    identityServiceGetOwnershipTransfer: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1GetOwnershipTransferResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/ownership-transfers/current`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceAcceptOwnershipTransfer
     * @request POST:/api/v1/organizations/{organizationId}/ownership-transfers/{transferId}/accept
     */
    identityServiceAcceptOwnershipTransfer: (
      organizationId: string,
      transferId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1AcceptOwnershipTransferResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/ownership-transfers/${transferId}/accept`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceDeclineOwnershipTransfer
     * @request POST:/api/v1/organizations/{organizationId}/ownership-transfers/{transferId}/decline
     */
    identityServiceDeclineOwnershipTransfer: (
      organizationId: string,
      transferId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1DeclineOwnershipTransferResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/ownership-transfers/${transferId}/decline`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRevokeOwnershipTransfer
     * @request POST:/api/v1/organizations/{organizationId}/ownership-transfers/{transferId}/revoke
     */
    identityServiceRevokeOwnershipTransfer: (
      organizationId: string,
      transferId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1RevokeOwnershipTransferResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/ownership-transfers/${transferId}/revoke`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRequestOrganizationDeletion
     * @request POST:/api/v1/organizations/{organizationId}/request-deletion
     */
    identityServiceRequestOrganizationDeletion: (
      organizationId: string,
      body: IdentityServiceRequestOrganizationDeletionBody,
      params: RequestParams = {},
    ) =>
      this.request<V1RequestOrganizationDeletionResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/request-deletion`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags IdentityService
     * @name IdentityServiceRestoreOrganization
     * @request POST:/api/v1/organizations/{organizationId}/restore
     */
    identityServiceRestoreOrganization: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1RestoreOrganizationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/restore`,
        method: "POST",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceListScenarioLinks
     * @request GET:/api/v1/organizations/{organizationId}/scenario-links
     */
    scenarioServiceListScenarioLinks: (
      organizationId: string,
      query?: {
        /** Specify exactly one side to list connected and available counterparts. */
        agentId?: string;
        scenarioId?: string;
      },
      params: RequestParams = {},
    ) =>
      this.request<V1ListScenarioLinksResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenario-links`,
        method: "GET",
        query: query,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceChangeScenarioLink
     * @request POST:/api/v1/organizations/{organizationId}/scenario-links
     */
    scenarioServiceChangeScenarioLink: (
      organizationId: string,
      body: ScenarioServiceChangeScenarioLinkBody,
      params: RequestParams = {},
    ) =>
      this.request<V1ChangeScenarioLinkResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenario-links`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceListScenarios
     * @request GET:/api/v1/organizations/{organizationId}/scenarios
     */
    scenarioServiceListScenarios: (
      organizationId: string,
      query?: {
        archived?: boolean;
      },
      params: RequestParams = {},
    ) =>
      this.request<V1ListScenariosResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios`,
        method: "GET",
        query: query,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceCreateScenario
     * @request POST:/api/v1/organizations/{organizationId}/scenarios
     */
    scenarioServiceCreateScenario: (
      organizationId: string,
      body: ScenarioServiceCreateScenarioBody,
      params: RequestParams = {},
    ) =>
      this.request<V1CreateScenarioResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceGetScenario
     * @request GET:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}
     */
    scenarioServiceGetScenario: (
      organizationId: string,
      scenarioId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1GetScenarioResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceDeleteScenario
     * @request DELETE:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}
     */
    scenarioServiceDeleteScenario: (
      organizationId: string,
      scenarioId: string,
      query?: {
        /**
         * Revision of the draft confirmed for permanent deletion.
         * @format int32
         */
        expectedRevision?: number;
      },
      params: RequestParams = {},
    ) =>
      this.request<V1DeleteScenarioResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}`,
        method: "DELETE",
        query: query,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceUpdateScenario
     * @request PUT:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}
     */
    scenarioServiceUpdateScenario: (
      organizationId: string,
      scenarioId: string,
      body: ScenarioServiceUpdateScenarioBody,
      params: RequestParams = {},
    ) =>
      this.request<V1UpdateScenarioResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}`,
        method: "PUT",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceSetScenarioArchived
     * @request POST:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}/archive
     */
    scenarioServiceSetScenarioArchived: (
      organizationId: string,
      scenarioId: string,
      body: ScenarioServiceSetScenarioArchivedBody,
      params: RequestParams = {},
    ) =>
      this.request<V1SetScenarioArchivedResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}/archive`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceDuplicateScenario
     * @request POST:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}/duplicate
     */
    scenarioServiceDuplicateScenario: (
      organizationId: string,
      scenarioId: string,
      body: ScenarioServiceDuplicateScenarioBody,
      params: RequestParams = {},
    ) =>
      this.request<V1DuplicateScenarioResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}/duplicate`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServicePreviewScenario
     * @request POST:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}/preview
     */
    scenarioServicePreviewScenario: (
      organizationId: string,
      scenarioId: string,
      body: ScenarioServicePreviewScenarioBody,
      params: RequestParams = {},
    ) =>
      this.request<V1PreviewScenarioResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}/preview`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServicePublishScenario
     * @request POST:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}/publish
     */
    scenarioServicePublishScenario: (
      organizationId: string,
      scenarioId: string,
      body: ScenarioServicePublishScenarioBody,
      params: RequestParams = {},
    ) =>
      this.request<V1PublishScenarioResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}/publish`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceSaveScenarioSource
     * @request PUT:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}/source
     */
    scenarioServiceSaveScenarioSource: (
      organizationId: string,
      scenarioId: string,
      body: ScenarioServiceSaveScenarioSourceBody,
      params: RequestParams = {},
    ) =>
      this.request<V1SaveScenarioSourceResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}/source`,
        method: "PUT",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceGetScenarioVersion
     * @request GET:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}/versions/{number}
     */
    scenarioServiceGetScenarioVersion: (
      organizationId: string,
      scenarioId: string,
      number: number,
      params: RequestParams = {},
    ) =>
      this.request<V1GetScenarioVersionResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}/versions/${number}`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceRestoreScenarioVersion
     * @request POST:/api/v1/organizations/{organizationId}/scenarios/{scenarioId}/versions/{number}/restore
     */
    scenarioServiceRestoreScenarioVersion: (
      organizationId: string,
      scenarioId: string,
      number: number,
      body: ScenarioServiceRestoreScenarioVersionBody,
      params: RequestParams = {},
    ) =>
      this.request<V1RestoreScenarioVersionResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/scenarios/${scenarioId}/versions/${number}/restore`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceStartSimulation
     * @request POST:/api/v1/organizations/{organizationId}/simulations
     */
    scenarioServiceStartSimulation: (
      organizationId: string,
      body: ScenarioServiceStartSimulationBody,
      params: RequestParams = {},
    ) =>
      this.request<V1StartSimulationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/simulations`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceStopSimulation
     * @request DELETE:/api/v1/organizations/{organizationId}/simulations/{simulationId}
     */
    scenarioServiceStopSimulation: (
      organizationId: string,
      simulationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1StopSimulationResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/simulations/${simulationId}`,
        method: "DELETE",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags ScenarioService
     * @name ScenarioServiceSendSimulationEvent
     * @request POST:/api/v1/organizations/{organizationId}/simulations/{simulationId}/events
     */
    scenarioServiceSendSimulationEvent: (
      organizationId: string,
      simulationId: string,
      body: ScenarioServiceSendSimulationEventBody,
      params: RequestParams = {},
    ) =>
      this.request<V1SendSimulationEventResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/simulations/${simulationId}/events`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceUpdateTestingLimits
     * @request PUT:/api/v1/organizations/{organizationId}/testing-limits
     */
    agentServiceUpdateTestingLimits: (
      organizationId: string,
      body: AgentServiceUpdateTestingLimitsBody,
      params: RequestParams = {},
    ) =>
      this.request<V1UpdateTestingLimitsResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/testing-limits`,
        method: "PUT",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServiceGetTestingUsage
     * @request GET:/api/v1/organizations/{organizationId}/testing-usage
     */
    agentServiceGetTestingUsage: (
      organizationId: string,
      params: RequestParams = {},
    ) =>
      this.request<V1GetTestingUsageResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/testing-usage`,
        method: "GET",
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags AgentService
     * @name AgentServicePreviewVoice
     * @request POST:/api/v1/organizations/{organizationId}/voice-preview
     */
    agentServicePreviewVoice: (
      organizationId: string,
      body: AgentServicePreviewVoiceBody,
      params: RequestParams = {},
    ) =>
      this.request<V1PreviewVoiceResponse, RpcStatus>({
        path: `/api/v1/organizations/${organizationId}/voice-preview`,
        method: "POST",
        body: body,
        type: ContentType.Json,
        format: "json",
        ...params,
      }),

    /**
     * No description
     *
     * @tags SystemService
     * @name SystemServicePing
     * @request GET:/api/v1/system/ping
     */
    systemServicePing: (params: RequestParams = {}) =>
      this.request<V1PingResponse, RpcStatus>({
        path: `/api/v1/system/ping`,
        method: "GET",
        format: "json",
        ...params,
      }),
  };
}
