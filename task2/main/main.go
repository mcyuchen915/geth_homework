package main

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"os"
	"time"

	"github.com/joho/godotenv"
	
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"

	counter "github.com/mcyuchen915/geth_homework/task2/contract"
)
func init() {
	// 默认从当前工作目录找 .env
	_ = godotenv.Load(".env", "../.env", "../../.env") // 生产环境没有 .env 时忽略错误，用系统环境变量兜底
}
func main() {
	ctx := context.Background()
	// 获取sepolia 测试网 rpc 地址
	sepoliaURL := os.Getenv("SEPOLIA_RPC_URL")

	if sepoliaURL == "" {
		log.Fatal("SEPOLIA_RPC_URL is not set")
	}

	// 连接 Sepolia RPC, 超时 60s
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := ethclient.DialContext(ctx, sepoliaURL)
	if err != nil {
		log.Fatalf("failed to connect to Ethereum node: %v", err)
	}
	defer client.Close()

	// 加载私钥hex
	privateKeyHex := os.Getenv("PRIVATE_KEY")
	if privateKeyHex == "" {
		log.Fatal("PRIVATE_KEY is not set")
	}
	// 转换私钥为 ecdsa 私钥
	privateKey, err := crypto.HexToECDSA(trim0x(privateKeyHex))
	if err != nil {
		log.Fatalf("invalid private key: %v", err)
	}
	// 获取链ID
	chainID, err := client.ChainID(ctx)
	if err != nil {
		log.Fatalf("failed to get chain id: %v", err)
	}
	// 创建 KeyedTransactor 用于部署合约
	auth, err := bind.NewKeyedTransactorWithChainID(privateKey, chainID)
	if err != nil {
		log.Fatal("auth failed:", err)
	}

	// 校验账户余额是否足以支付部署 gas
	balance, err := client.BalanceAt(ctx, auth.From, nil)
	if err != nil {
		log.Fatal("query balance failed:", err)
	}
	fmt.Printf("账户 %s 余额: %s ETH\n", auth.From.Hex(), weiToEth(balance))
	// 获取建议的 gas 价格
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		log.Fatal("get gas price failed:", err)
	}

	// 部署预估 gas（Counter 字节码较短，30 万 gas 足够保守）
	const deployGasEstimate = 300000
	estimatedCost := new(big.Int).Mul(gasPrice, big.NewInt(deployGasEstimate))
	fmt.Printf("estimated deploy gas price: %s wei, estimated cost: %s ETH\n", gasPrice.String(), weiToEth(estimatedCost))

	if balance.Cmp(estimatedCost) < 0 {
		log.Fatalf("insufficient balance: neee at least %s wei, now have %s ETH", weiToEth(estimatedCost), weiToEth(balance))
	}
	
	//部署合约
	address, tx, instance, err := counter.DeployCounter(auth, client)
	if err != nil {
		log.Fatal("deploy failed:", err)
	}
	fmt.Println("deploy tx hash:", tx.Hash().Hex())
	fmt.Println("contract address:", address.Hex())

	// 等待部署交易上链
	receipt, err := bind.WaitMined(ctx, client, tx)
	if err != nil {
		log.Fatal("wait mined failed:", err)
	}
	if receipt.Status == 0 {
		log.Fatal("deploy tx execution failed")
	}

	fmt.Printf("deploy comfirmed, block: %d, costed gas: %d\n", receipt.BlockNumber, receipt.GasUsed)

	// 读取部署后的初始值
	initial, err := instance.Number(nil)
	if err != nil {
		log.Fatal("read initial number failed:", err)
	}
	fmt.Println("initial number:", initial)

	// 调用 increment()（写操作）
	incrementTx, err := instance.Increment(auth)
	if err != nil {
		log.Fatal("call increment failed:", err)
	}
	fmt.Println("increment tx hash:", incrementTx.Hash().Hex())

	// 等待 increment 交易上链
	incrementReceipt, err := bind.WaitMined(ctx, client, incrementTx)
	if err != nil {
		log.Fatal("wait increment mined failed:", err)
	}
	if incrementReceipt.Status == 0 {
		log.Fatal("increment tx execution failed")
	}
	fmt.Printf("increment comfirmed, block: %d, costed gas: %d\n", incrementReceipt.BlockNumber, incrementReceipt.GasUsed)

	// 再次读取验证
	after, err := instance.Number(nil)
	if err != nil {
		log.Fatal("read latest number failed:", err)
	}
	fmt.Println("call increment lasted number:", after)

	// 附：如需与已部署合约交互，跳过部署步骤，直接用 counter.NewCounter 绑定地址
}

// trim0x 移除十六进制字符串前缀 "0x"
func trim0x(s string) string {
	if len(s) >= 2 && s[:2] == "0x" {
		return s[2:]
	}
	return s
}

// weiToEth 将 wei 转为可读的 ETH 字符串（保留 6 位小数）
func weiToEth(wei *big.Int) string {
	eth := new(big.Float).SetInt(wei)
	eth.Quo(eth, big.NewFloat(1e18))
	return eth.Text('f', 6)
}
