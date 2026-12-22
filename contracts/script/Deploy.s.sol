// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Script, console} from "forge-std/Script.sol";
import {BatchSweep} from "../src/BatchSweep.sol";
import {MockERC20} from "../src/MockERC20.sol";

/// @notice 一键部署：BatchSweep + MockERC20 ×N（TokenA/TokenB）+ 初始化授权 + mint
///
/// 环境变量（.env 或 CLI export；均提供 anvil 默认值）：
///   DEPLOYER_PRIVATE_KEY  部署者（= 合约 owner）；默认 anvil 预置 key0
///   SWEEP_TARGET          归集钱包地址（wallet_svr 的 wallet:sweep，sign_svr 启动日志可查）
///   OPERATOR_ADDRESS      操作者（默认手续费钱包 wallet:fee；本地演示可先填 SWEEP_TARGET）
///   TOKEN_COUNT           部署代币数量（默认 2）
///   MINT_TO               mint 接收地址（默认 deployer，用于模拟用户付款）
///   MINT_AMOUNT           每币 mint 量（默认 1,000,000e18）
///
/// 运行（anvil 本地）：
///   cd contracts && forge script script/Deploy.s.sol \
///     --rpc-url http://127.0.0.1:8545 --broadcast
/// 部署产物地址写入 wallet_svr.yaml（Chain.BatchSweepAddr / Chain.TokenAddrs）。
contract Deploy is Script {
    function run() external {
        uint256 deployerKey = vm.envOr(
            "DEPLOYER_PRIVATE_KEY",
            uint256(0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80) // anvil key0
        );
        address sweepTarget = vm.envAddress("SWEEP_TARGET");
        address operator = vm.envOr("OPERATOR_ADDRESS", sweepTarget);
        uint256 tokenCount = vm.envOr("TOKEN_COUNT", uint256(2));
        address mintTo = vm.envOr("MINT_TO", vm.addr(deployerKey));
        uint256 mintAmount = vm.envOr("MINT_AMOUNT", uint256(1_000_000e18));

        address deployer = vm.addr(deployerKey);
        vm.startBroadcast(deployerKey);

        BatchSweep sweep = new BatchSweep(deployer, sweepTarget);
        sweep.setOperator(operator, true);
        console.log("BatchSweep:", address(sweep));
        console.log("  owner        :", deployer);
        console.log("  sweepTarget  :", sweepTarget);
        console.log("  operator     :", operator);

        for (uint256 i = 0; i < tokenCount; i++) {
            string memory idx = vm.toString(i + 1);
            MockERC20 token = new MockERC20(
                string.concat("Token", idx),
                string.concat("TK", idx),
                deployer
            );
            token.mint(mintTo, mintAmount);
            console.log(string.concat("Token", idx, ":"), address(token));
            console.log(string.concat("  mint ", idx, " -> "), mintTo, mintAmount);
        }

        vm.stopBroadcast();
        console.log("DONE - fill Chain config in service/wallet_svr/etc/wallet_svr.yaml");
    }
}
