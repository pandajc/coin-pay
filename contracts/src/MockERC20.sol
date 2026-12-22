// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {ERC20} from "@openzeppelin/contracts/token/ERC20/ERC20.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";

/// @title MockERC20 —— 演示/测试用稳定代币（直接复用 OZ ERC20，不自写逻辑）
/// @notice 仅 owner 可 mint；18 位精度（ERC20 默认）
contract MockERC20 is ERC20, Ownable {
    constructor(string memory name, string memory symbol, address initialOwner)
        ERC20(name, symbol)
        Ownable(initialOwner)
    {}

    /// @notice 仅 owner（部署脚本用它给测试账户/收款地址 mint）
    function mint(address to, uint256 amount) external onlyOwner {
        _mint(to, amount);
    }
}
