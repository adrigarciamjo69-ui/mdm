/** «1 token» / «2 tokens». */
export function tokensCount(n: number): string {
  return `${n} ${n === 1 ? "token" : "tokens"}`;
}
