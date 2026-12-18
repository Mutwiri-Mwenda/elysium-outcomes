# HIP-4 Go SDK interface for Track B

Import `github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4`. Development builds use Go 1.26.12. Stable testing/synctest uses the default experiment configuration.

## Reads and identifiers

```go
func NewClient(cfg Config) (*Client, error)
func (*Client) OutcomeMeta(ctx context.Context) (*OutcomeSnapshot, error)
func (OutcomeSnapshot) FindOutcome(id OutcomeID) (Outcome, bool)
func (OutcomeSnapshot) FindQuestion(id QuestionID) (Question, bool)
func (OutcomeSnapshot) QuestionLinks(id OutcomeID) []OutcomeQuestionLink
func (OutcomeSnapshot) RawJSON() json.RawMessage
func (Outcome) Side(index SideIndex) (OutcomeSide, bool)
func ParseDescription(name, raw string) OutcomeDescription
func (OutcomeDescription) BinaryPrice() (BinaryPriceDescription, error)

func EncodeOutcome(outcome OutcomeID, side SideIndex) (OutcomeEncoding, error)
func (OutcomeEncoding) Decode() (OutcomeID, SideIndex, error)
func (OutcomeEncoding) Coin() (Coin, error)
func (OutcomeEncoding) Token() (OutcomeToken, error)
func (OutcomeEncoding) Asset() (AssetID, error)
func DecodeOutcomeCoin(coin Coin) (OutcomeID, SideIndex, error)
func DecodeOutcomeToken(token OutcomeToken) (OutcomeID, SideIndex, error)
func DecodeOutcomeAsset(asset AssetID) (OutcomeID, SideIndex, error)

func (*Client) OutcomeOrderBook(ctx context.Context, encoding OutcomeEncoding) (*OrderBook, error)
func (*Client) SpotBalances(ctx context.Context, address Address) (*AccountBalances, error)
func (*Client) OutcomeSettlement(ctx context.Context, id OutcomeID) (*OutcomeSettlementReport, error)
```

Configure the client with an explicit `Network` (`Mainnet` or `Testnet`). Scope outcome references by network and use the side names returned in metadata. `OutcomeID`, `QuestionID`, `OutcomeEncoding`, `AssetID` and `TokenIndex` are distinct unsigned 64-bit types. `SideIndex` accepts 0 and 1. `Coin` and `OutcomeToken` are strings with distinct `#` and `+` representations for outcome sides. `Address` holds 20-byte hexadecimal address text with a `0x` prefix. Retain unsigned integer precision when adapting these values for JavaScript, for example by transmitting IDs as decimal strings in an application DTO.

## Exact values and calculations

```go
func ParseDecimal(text string) (Decimal, error)
func (Decimal) String() string
func (Decimal) Validate() error
func (Decimal) Cmp(other Decimal) (int, error)
func (Decimal) Add(other Decimal) (Decimal, error)
func (Decimal) Sub(other Decimal) (Decimal, error)
func (Decimal) Mul(other Decimal) (Decimal, error)
func (Decimal) Quo(divisor Decimal, scale int, mode RoundingMode) (Decimal, error)

func (OrderBook) Bids() []BookLevel
func (OrderBook) Asks() []BookLevel
func (OrderBook) BestBid() (BookLevel, error)
func (OrderBook) BestAsk() (BookLevel, error)
func (OrderBook) Midpoint() (Decimal, error)
func (OrderBook) AbsoluteSpread() (Decimal, error)
func (OrderBook) RelativeSpread(scale int, mode RoundingMode) (Decimal, error)
func (OrderBook) Depth(side BookSide) (BookDepth, error)
func (OutcomeTrade) Notional() (Decimal, error)
func (SpotBalance) OutcomeSide() (OutcomeID, SideIndex, bool)
func (SpotBalance) TotalLessHold() (Decimal, error)
func (SettlementFraction) Complement() (SettlementFraction, error)
```

- `Decimal` stores signed fixed-point text. Parsing and JSON preserve the original spelling, including trailing zeros. The zero value of the Go type is invalid. Use `Decimal("0")` for numeric zero. Exact addition, subtraction and multiplication emit canonical text. Division emits exactly the requested fractional scale in the range 0 through `MaxDivisionScale` (128). Choose `RoundExact`, `RoundTowardZero`, `RoundFloor`, `RoundCeiling` or `RoundHalfEven`. Scale is a division output setting.
- `OrderBook` has network, coin, raw unsigned time and a bid/ask pair. `BookLevel` has decimal price and quantity and an unsigned order count. Best prices scan wire levels, with the first level selected at a numeric tie. Midpoint and spreads require both sides and preserve signed spreads for crossed top prices. Midpoint is an arithmetic reference value. Absolute spread uses price units. Relative spread is a unitless ratio and errors at a zero midpoint. `BookDepth` sums quantity and price-times-quantity over one snapshot side selected by `BookBid` or `BookAsk`. Empty sides have zero depth. Complementary books expose shared liquidity. Use each snapshot independently. [HIP-4 mechanics](https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets)
- `AccountBalances` holds the requested address, client network, and reported `[]SpotBalance`. Each entry has `Coin`, `Token Optional[TokenIndex]`, and exact `Total`, `Hold` and `EntryNotional`. `TotalLessHold` is the signed arithmetic difference of two wire fields. Spendable and withdrawable amounts depend on account context. [Account abstraction modes](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/account-abstraction-modes)
- `OutcomeSettlementReport` contains `Network` and a `SettledOutcome` with the historical `Spec`, exact `SettleFraction`, opaque `Details` and optional `Question`. The complementary fraction is exactly one minus the reported fraction. It describes a fraction of the quote token. The report is an unauthenticated Hyperliquid API observation. Elysium proof verification, denomination conversion and payout rounding are outside the SDK. [HIP-4 mechanics](https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets)
- `OutcomeTrade` decodes offline records with coin, raw side code, exact price and quantity, unsigned time and trade ID, hash text, and optional participant addresses. Keep network provenance with the dataset. Preserve rows that share a hash. `Notional` computes price times base quantity for a single supplied row. There is no live recent-trades method. [Trade admission audit](../research/hip4-recent-trades.md)

## Missing values and errors

- A null order book or settlement report returns a nil result and nil error. An empty book or empty account balance list remains an observed result. A missing settlement report leaves lifecycle state unknown.
- `Optional[T].IsZero()` identifies omission, `IsNull()` identifies explicit null, and `Get() (T, bool)` identifies a present value, including zero. Book and balance JSON describes the upstream wire shape. Retain their source network explicitly in application DTOs.
- Identify HTTP status and malformed responses with `errors.As` and `*HTTPError` or `*DecodeError`. Cancellation, response limits and admission errors are available through the SDK's existing wrapping. Malformed decimals and raw model values wrap `ErrInvalidDomainModel`.
- Arithmetic uses `ErrDivisionByZero`, `ErrDecimalScale`, `ErrRoundingMode` and `ErrInexactDivision`. Book calculations can return `ErrEmptyBookSide` and `ErrInvalidBookSide`. `ErrCrossedBook` is retained for compatibility; current spread methods preserve signed crossed spreads. A rejected calculation leaves the original snapshot intact.

See the [protocol evidence matrix](../research/hip4-market-data.md) for request weights and field provenance.

## Track C native reconciliation reads

The combined application retains `NativeOrderStatus(ctx, owner, oid)`, `NativeOpenOrders(ctx, owner)` and `NativeUserFills(ctx, owner)` as library-only native owner reads. They do not expose a public execution API or enable writes. Native identifiers remain uint64/string and financial quantities remain exact Decimal values. Unknown order IDs do not prove rejection; recent fills are bounded and cannot prove historical absence.

`NativeUserFills` reserves 121 weight units before every attempt, including retries. The default 40-unit burst intentionally rejects it before HTTP. Use only an explicitly coordinated shared egress budget; never add an independent fills limiter. Other dynamically weighted endpoints remain blocked. The A/B runtime-token manifest records its historical checkpoint, not a promise that C adds no new SDK declarations. The public documentation checker remains enabled for all new declarations.


## Public real-time market observations

Construct `NewMarketStream(MarketStreamConfig{})` once per application. Construction opens no sockets. Start its single-lifecycle `Run(ctx)` in an owned goroutine, then call `Subscribe(ctx, network, encoding)` for each consumer. Each returned subscription shares logical/physical upstream interest with other consumers of that key. Read `Latest()` immediately and after each coalesced `Updates()` notification; notifications are hints, not a message history. Call `Close()` on subscriptions and the shared service. Context cancellation releases ownership automatically.

`MarketObservation` contains a defensive `Book`, first `ReceivedAt`, physical `Generation`, logical `InterestGeneration`, and retrieval-time `Fresh`. A byte-identical source replay does not extend receipt freshness or rehabilitate an old connection's observation. `Status(network)` reports worker lifecycle separately from `Connected` and the latest attempted `ConnectionGeneration`; running is not proof of connection health. Use a timer to re-evaluate freshness when books are quiet.

Defaults bound storage to 200 interested books across both networks, 15 seconds of source/receipt age, 16 MiB total snapshot bytes, 1 MiB per book, and 200 levels. Configuration may reduce snapshot capacity and age. Total consumer references and notifier watchers have independent bounds. Final release deletes a book and reclaims its bytes; no per-market historical generation map is retained. The globally monotonic interest counter fails closed at uint64 exhaustion.

Hyperliquid acknowledgements contain coin and method, not our local generation. An ambiguous same-connection coin reuse conservatively closes that connection. Sequential lifecycle recycles are paced at least six seconds apart to accommodate both network workers within the shared 20-attempt/minute budget. Transient transport failures retain their separate six-attempt bounded backoff; terminal protocol failures remain terminal. `Close`/context cancellation interrupts backoff. There is at most one active physical worker per network, including while reconnecting, and workers relinquish their connections when the final network interest disappears.

See [Track D verification](../integration/track-d-realtime-market-data.md) for tested boundaries and browser integration. No streaming API authorizes, signs or executes a financial action.
